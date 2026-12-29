// JNI bridge for casa.cassidy.boldly.term.Native. Thin: converts Java
// arrays and strings, then calls the Go functions in main.go.
#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

#define F(name) Java_casa_cassidy_boldly_term_Native_##name

static JavaVM *vm;
static jclass nativeClass;
static jmethodID signMethod;

JNIEXPORT jint JNI_OnLoad(JavaVM *v, void *r) {
  vm = v;
  JNIEnv *e;
  if ((*v)->GetEnv(v, (void **)&e, JNI_VERSION_1_6) != JNI_OK) return -1;
  jclass k = (*e)->FindClass(e, "casa/cassidy/boldly/term/Native");
  nativeClass = (*e)->NewGlobalRef(e, k);
  signMethod = (*e)->GetStaticMethodID(e, k, "sign", "([B)[B");
  return JNI_VERSION_1_6;
}

// Called from Go on its own thread: attach, call Native.sign, copy the DER out.
int bt_sign(const char *data, int n, char *out, int cap) {
  JNIEnv *e;
  int attached = 0;
  if ((*vm)->GetEnv(vm, (void **)&e, JNI_VERSION_1_6) == JNI_EDETACHED) {
    if ((*vm)->AttachCurrentThread(vm, (void *)&e, NULL) != 0) return -1;
    attached = 1;
  }
  jbyteArray in = (*e)->NewByteArray(e, n);
  (*e)->SetByteArrayRegion(e, in, 0, n, (const jbyte *)data);
  jbyteArray sig = (jbyteArray)(*e)->CallStaticObjectMethod(e, nativeClass, signMethod, in);
  int len = -1;
  if ((*e)->ExceptionCheck(e)) (*e)->ExceptionClear(e);
  else if (sig != NULL) {
    len = (*e)->GetArrayLength(e, sig);
    if (len > cap) len = -1;
    else (*e)->GetByteArrayRegion(e, sig, 0, len, (jbyte *)out);
  }
  (*e)->DeleteLocalRef(e, in);
  if (sig != NULL) (*e)->DeleteLocalRef(e, sig);
  if (attached) (*vm)->DetachCurrentThread(vm);
  return len;
}

static char *dup(JNIEnv *e, jstring s) {
  const char *c = (*e)->GetStringUTFChars(e, s, NULL);
  char *d = strdup(c);
  (*e)->ReleaseStringUTFChars(e, s, c);
  return d;
}

JNIEXPORT jint JNICALL F(open)(JNIEnv *e, jclass k, jint cols, jint rows, jstring argv, jstring env, jstring dir) {
  char *a = dup(e, argv), *v = dup(e, env), *d = dup(e, dir);
  jint h = btOpen(cols, rows, a, v, d);
  free(a); free(v); free(d);
  return h;
}

JNIEXPORT void JNICALL F(input)(JNIEnv *e, jclass k, jint h, jbyteArray b) {
  jsize n = (*e)->GetArrayLength(e, b);
  jbyte *p = (*e)->GetByteArrayElements(e, b, NULL);
  btInput(h, (char *)p, n);
  (*e)->ReleaseByteArrayElements(e, b, p, JNI_ABORT);
}

JNIEXPORT void JNICALL F(resize)(JNIEnv *e, jclass k, jint h, jint cols, jint rows) { btResize(h, cols, rows); }
JNIEXPORT jlong JNICALL F(gen)(JNIEnv *e, jclass k, jint h) { return btGen(h); }

JNIEXPORT void JNICALL F(state)(JNIEnv *e, jclass k, jint h, jintArray out) {
  jint *p = (*e)->GetIntArrayElements(e, out, NULL);
  btState(h, (int32_t *)p);
  (*e)->ReleaseIntArrayElements(e, out, p, 0);
}

JNIEXPORT jint JNICALL F(rows)(JNIEnv *e, jclass k, jint h, jint from, jint count, jintArray out) {
  jsize cap = (*e)->GetArrayLength(e, out);
  jint *p = (*e)->GetPrimitiveArrayCritical(e, out, NULL);
  jint n = btRows(h, from, count, (int32_t *)p, cap);
  (*e)->ReleasePrimitiveArrayCritical(e, out, p, 0);
  return n;
}

JNIEXPORT jstring JNICALL F(extra)(JNIEnv *e, jclass k, jint i) {
  char *s = btExtra(i);
  jstring r = (*e)->NewStringUTF(e, s);
  free(s);
  return r;
}

JNIEXPORT jstring JNICALL F(title)(JNIEnv *e, jclass k, jint h) {
  char *s = btTitle(h);
  jstring r = (*e)->NewStringUTF(e, s);
  free(s);
  return r;
}

JNIEXPORT jint JNICALL F(openSSH)(JNIEnv *e, jclass k, jint cols, jint rows, jstring host, jint port, jstring user, jstring pub, jstring hostKey, jstring command) {
  char *h = dup(e, host), *u = dup(e, user), *p = dup(e, pub), *hk = dup(e, hostKey), *c = dup(e, command);
  jint r = btOpenSSH(cols, rows, h, port, u, p, hk, c);
  free(h); free(u); free(p); free(hk); free(c);
  return r;
}

JNIEXPORT jstring JNICALL F(banner)(JNIEnv *e, jclass k) {
  char *s = btBanner();
  jstring r = (*e)->NewStringUTF(e, s);
  free(s);
  return r;
}

JNIEXPORT jbyteArray JNICALL F(runSSH)(JNIEnv *e, jclass k, jstring host, jint port, jstring user, jstring pub, jstring hostKey, jstring command) {
  char *h = dup(e, host), *u = dup(e, user), *p = dup(e, pub), *hk = dup(e, hostKey), *c = dup(e, command);
  int n = 0;
  char *out = btRunSSH(h, port, u, p, hk, c, &n);
  free(h); free(u); free(p); free(hk); free(c);
  if (!out) return NULL;
  jbyteArray r = (*e)->NewByteArray(e, n);
  (*e)->SetByteArrayRegion(e, r, 0, n, (const jbyte *)out);
  free(out);
  return r;
}

JNIEXPORT jstring JNICALL F(error)(JNIEnv *e, jclass k) {
  char *s = btError();
  jstring r = (*e)->NewStringUTF(e, s);
  free(s);
  return r;
}

JNIEXPORT void JNICALL F(close)(JNIEnv *e, jclass k, jint h) { btClose(h); }
