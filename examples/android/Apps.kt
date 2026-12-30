package casa.cassidy.boldly.apps

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.os.Binder
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.Message
import android.os.Messenger
import android.os.Parcel
import android.os.RemoteException
import android.util.Log
import java.security.MessageDigest

// Apps is Boldly's side of docs/android.md, with Android's framework only: it finds the
// apps that offer capabilities, reads each one's file, and calls their verbs. What may be
// called is not decided here: the launcher turns each app on after the person has seen it,
// and asks before acts, private reads and sends.
//
// The manifest needs <queries><intent><action android:name="casa.cassidy.boldly.CAPABILITIES" />
// </intent></queries>. Call find() again when LauncherApps says a package changed.
class Apps(private val context: Context) {
  // One app that offers capabilities: its package, its signing certificate (SHA-256, hex,
  // for the approval screen and to notice a new key), and its file as it ships it.
  data class Offer(val pkg: String, val label: String, val cert: String, val file: String)

  // What a call ends in: a result as JSON text, or an error with its code
  // (away, denied, unknown, failed).
  sealed interface Answer {
    data class Result(val json: String) : Answer
    data class Error(val code: String, val text: String) : Answer
  }

  // Every installed app that offers capabilities. A file that can't be read is left out
  // (the engine says which, when it parses those it got).
  fun find(): List<Offer> {
    val pm = context.packageManager
    val found = pm.queryIntentServices(Intent(ACTION), PackageManager.GET_META_DATA)
    return found.mapNotNull { info ->
      val s = info.serviceInfo ?: return@mapNotNull null
      val res = s.metaData?.getInt(META, 0) ?: 0
      if (res == 0 || !s.exported) return@mapNotNull null
      try {
        val file =
          pm.getResourcesForApplication(s.applicationInfo).openRawResource(res).use {
            String(it.readBytes(), Charsets.UTF_8)
          }
        Offer(s.packageName, s.applicationInfo.loadLabel(pm).toString(), cert(s.packageName), file)
      } catch (e: Exception) {
        null
      }
    }
  }

  // Run one verb of the app pkg; params is a JSON object as text. done is called once, on
  // the main thread.
  fun call(pkg: String, verb: String, params: String, done: (Answer) -> Unit) {
    val id = next++
    calls[id] = Pending(pkg, done)
    val sent = link(pkg) { to ->
      val msg = Message.obtain(null, CALL)
      msg.data = Bundle().apply {
        putInt("id", id)
        putString("verb", verb)
        putString("params", params)
      }
      msg.replyTo = replies
      to.send(msg)
    }
    if (!sent) finish(id, Answer.Error("away", "can't reach $pkg"))
    main.postDelayed({ finish(id, Answer.Error("away", "$pkg didn't answer")) }, TIMEOUT)
  }

  // Hear when event happens in pkg, for as long as it stays bound. what is called with
  // the event's name; read what's new through the event's read verb.
  fun watch(pkg: String, event: String, what: (String) -> Unit) {
    watching.getOrPut(pkg) { mutableMapOf() }[event] = what
    link(pkg) { to ->
      val msg = Message.obtain(null, WATCH)
      msg.data = Bundle().apply { putString("event", event) }
      msg.replyTo = replies
      to.send(msg)
    }
  }

  // Let go of every app.
  fun close() {
    for (l in links.values) runCatching { context.unbindService(l.connection) }
    links.clear()
    uids.clear()
    for (id in calls.keys.toList()) finish(id, Answer.Error("away", "closed"))
  }

  private class Pending(val pkg: String, val done: (Answer) -> Unit)

  private class Link(val connection: ServiceConnection) {
    var to: Messenger? = null
    val waiting = mutableListOf<(Messenger) -> Unit>()
  }

  private val main = Handler(Looper.getMainLooper())
  private val calls = mutableMapOf<Int, Pending>()
  private val links = mutableMapOf<String, Link>()
  private val watching = mutableMapOf<String, MutableMap<String, (String) -> Unit>>()
  private var next = 1

  // Only the apps we bound may answer, checked on the binder's own thread before
  // anything of theirs is read: an app's file is only its claim, and nothing an app
  // sends may end Boldly.
  private val handler =
    Handler(Looper.getMainLooper()) { msg ->
      try {
        heard(msg)
      } catch (e: Throwable) {
        Log.w("Apps", "an answer that can't be read", e)
      }
      true
    }

  private val inbox = Messenger(handler)

  private val gate =
    object : Binder() {
      override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
        if (from(Binder.getCallingUid()) == null) return false
        return inbox.binder.transact(code, data, reply, flags)
      }
    }

  private val replies = Messenger(gate)

  // Uids of the apps bound now, by package, kept as each binds: read on binder threads.
  private val uids = java.util.concurrent.ConcurrentHashMap<Int, String>()

  private fun from(uid: Int): String? = uids[uid]

  private fun heard(msg: Message) {
    val pkg = from(msg.sendingUid) ?: return
    val b = msg.data
    when (msg.what) {
      RESULT -> answered(pkg, b.getInt("id"), Answer.Result(b.getString("result") ?: "null"))
      ERROR ->
        answered(pkg, b.getInt("id"), Answer.Error(b.getString("code") ?: "failed", b.getString("text") ?: ""))
      NEWS -> {
        val event = b.getString("event") ?: return
        watching[pkg]?.get(event)?.invoke(event)
      }
    }
  }

  // An answer counts only from the app it was asked of.
  private fun answered(pkg: String, id: Int, answer: Answer) {
    if (calls[id]?.pkg == pkg) finish(id, answer)
  }

  private fun finish(id: Int, answer: Answer) {
    val p = calls.remove(id) ?: return
    p.done(answer)
  }

  // Send through pkg's Messenger once bound; false if it can't be bound at all.
  private fun link(pkg: String, send: (Messenger) -> Unit): Boolean {
    val l = links[pkg]
    if (l != null) {
      val to = l.to
      if (to == null) l.waiting += send else trySend(pkg, to, send)
      return true
    }
    val connection =
      object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName, binder: IBinder) {
          val link = links[pkg] ?: return
          val to = Messenger(binder)
          link.to = to
          val queued = link.waiting.toList()
          link.waiting.clear()
          for (s in queued) trySend(pkg, to, s)
        }

        override fun onServiceDisconnected(name: ComponentName) {
          drop(pkg)
        }

        override fun onBindingDied(name: ComponentName) {
          drop(pkg)
        }
      }
    val intent = Intent(ACTION).setPackage(pkg)
    runCatching { uids[context.packageManager.getPackageUid(pkg, 0)] = pkg }
    val made = Link(connection).also { it.waiting += send }
    links[pkg] = made
    val bound = runCatching { context.bindService(intent, connection, Context.BIND_AUTO_CREATE) }.getOrDefault(false)
    if (!bound) {
      links.remove(pkg)
      uids.values.remove(pkg)
      runCatching { context.unbindService(connection) }
    }
    return bound
  }

  private fun trySend(pkg: String, to: Messenger, send: (Messenger) -> Unit) {
    try {
      send(to)
    } catch (e: RemoteException) {
      drop(pkg)
    }
  }

  // The app went away: its calls are away, and the next call binds again. Watches
  // are kept and sent again then.
  private fun drop(pkg: String) {
    links.remove(pkg)?.let { runCatching { context.unbindService(it.connection) } }
    uids.values.remove(pkg)
    for ((id, p) in calls.toList()) if (p.pkg == pkg) finish(id, Answer.Error("away", "$pkg stopped"))
    val events = watching[pkg] ?: return
    main.post { for ((event, what) in events.toList()) watch(pkg, event, what) }
  }

  private fun cert(pkg: String): String {
    val info = context.packageManager.getPackageInfo(pkg, PackageManager.GET_SIGNING_CERTIFICATES)
    val signers = info.signingInfo?.apkContentsSigners ?: return ""
    val digest = MessageDigest.getInstance("SHA-256")
    return signers.joinToString(",") { s -> digest.digest(s.toByteArray()).joinToString("") { "%02X".format(it) } }
  }

  companion object {
    const val ACTION = "casa.cassidy.boldly.CAPABILITIES"
    const val META = "casa.cassidy.boldly.capabilities"
    const val CALL = 1
    const val RESULT = 2
    const val ERROR = 3
    const val WATCH = 4
    const val UNWATCH = 5
    const val NEWS = 6
    const val TIMEOUT = 30_000L
  }
}
