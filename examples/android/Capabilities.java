package casa.cassidy.boldly.capabilities;

import android.app.Service;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.os.Bundle;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;
import android.os.Message;
import android.os.Messenger;
import android.os.RemoteException;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;

// Capabilities is the whole app side of docs/android.md, with Android's framework only.
// Copy this file into an app, extend it, and declare the subclass in the manifest:
//
//   <service android:name=".MyCapabilities" android:exported="true">
//     <intent-filter><action android:name="casa.cassidy.boldly.CAPABILITIES" /></intent-filter>
//     <meta-data android:name="casa.cassidy.boldly.capabilities" android:resource="@raw/boldly" />
//   </service>
//
// res/raw/boldly.json says what it can do. call() answers one verb; news() tells every
// caller watching an event that it happened. Who may call is the app's to say: allowed()
// trusts the apps signed with a key in TRUSTED, and nobody else, unless a subclass says.
public abstract class Capabilities extends Service {
  public static final int CALL = 1, RESULT = 2, ERROR = 3, WATCH = 4, UNWATCH = 5, NEWS = 6;

  // Boldly and Boldly Terminal's signing certificate, SHA-256.
  public static final String BOLDLY =
      "8DD1C4937A145C102707ECED36A4BA9DDB441CF822F3E3A37963E871C12CAF98";

  // One verb's answer, given once, from any thread.
  public interface Reply {
    void result(String json);

    // code: "away" (try later), "denied", "unknown" (no such verb), "failed".
    void error(String code, String text);
  }

  // Answer verb with params (a JSON object, as text). caller is the calling package.
  protected abstract void call(String caller, String verb, String params, Reply reply);

  // The certificates (SHA-256, hex) whose apps may call at all. Each verb's own approval
  // is still the caller's to ask the person; an app can refuse more in call().
  protected Set<String> trusted() {
    Set<String> s = new HashSet<>();
    s.add(BOLDLY);
    return s;
  }

  // Tell every caller watching event that it happened. It carries no data: they read it
  // back through the event's read verb, so a read they may not do stays undone.
  protected final void news(String event) {
    main.post(
        () -> {
          Set<Messenger> to = watchers.get(event);
          if (to == null) return;
          for (Messenger m : new HashSet<>(to)) {
            Message msg = Message.obtain(null, NEWS);
            Bundle b = new Bundle();
            b.putString("event", event);
            msg.setData(b);
            try {
              m.send(msg);
            } catch (RemoteException e) {
              to.remove(m); // gone: it binds again and watches again
            }
          }
        });
  }

  private final Handler main = new Handler(Looper.getMainLooper(), this::handle);
  private final Messenger messenger = new Messenger(main);
  private final Map<String, Set<Messenger>> watchers = new HashMap<>();

  @Override
  public IBinder onBind(Intent intent) {
    return messenger.getBinder();
  }

  private boolean handle(Message msg) {
    Messenger to = msg.replyTo;
    Bundle in = msg.getData();
    int id = in.getInt("id");
    String caller = allowed(msg.sendingUid);
    if (to == null) return true;
    if (caller == null) {
      send(to, ERROR, id, "code", "denied", "text", "this app may not call " + getPackageName());
      return true;
    }
    switch (msg.what) {
      case CALL:
        String verb = in.getString("verb", "");
        String params = in.getString("params", "{}");
        call(
            caller,
            verb,
            params,
            new Reply() {
              boolean done;

              public synchronized void result(String json) {
                if (done) return;
                done = true;
                send(to, RESULT, id, "result", json, null, null);
              }

              public synchronized void error(String code, String text) {
                if (done) return;
                done = true;
                send(to, ERROR, id, "code", code, "text", text);
              }
            });
        return true;
      case WATCH:
        watchers.computeIfAbsent(in.getString("event", ""), k -> new HashSet<>()).add(to);
        return true;
      case UNWATCH:
        Set<Messenger> s = watchers.get(in.getString("event", ""));
        if (s != null) s.remove(to);
        return true;
      default:
        return false;
    }
  }

  // The calling package, if one of the uid's packages is signed with a trusted key.
  private String allowed(int uid) {
    PackageManager pm = getPackageManager();
    String[] pkgs = pm.getPackagesForUid(uid);
    if (pkgs == null) return null;
    for (String pkg : pkgs) {
      for (String cert : trusted()) {
        if (pm.hasSigningCertificate(pkg, hex(cert), PackageManager.CERT_INPUT_SHA256)) {
          return pkg;
        }
      }
    }
    return null;
  }

  private static byte[] hex(String s) {
    byte[] b = new byte[s.length() / 2];
    for (int i = 0; i < b.length; i++) {
      b[i] = (byte) Integer.parseInt(s.substring(2 * i, 2 * i + 2), 16);
    }
    return b;
  }

  private static void send(Messenger to, int what, int id, String k1, String v1, String k2, String v2) {
    Message msg = Message.obtain(null, what);
    Bundle b = new Bundle();
    b.putInt("id", id);
    if (k1 != null) b.putString(k1, v1);
    if (k2 != null) b.putString(k2, v2);
    msg.setData(b);
    try {
      to.send(msg);
    } catch (RemoteException e) {
      // The caller went away; nobody is waiting for this answer.
    }
  }
}
