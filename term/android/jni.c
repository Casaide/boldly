// JNI bridge for casa.cassidy.boldly.term.Native. Thin: converts Java
// arrays and strings, then calls the Go functions in main.go.
#include <jni.h>
#include <stdlib.h>
#include <string.h>
#include "_cgo_export.h"

#define F(name) Java_casa_cassidy_boldly_term_Native_##name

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

JNIEXPORT void JNICALL F(close)(JNIEnv *e, jclass k, jint h) { btClose(h); }
