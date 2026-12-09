# libwebrtc calls into its Java classes from native code by name.
-keep class org.webrtc.** { *; }
-dontwarn org.webrtc.**
# JNI_OnLoad of libjingle_peerconnection_so.so looks up org.jni_zero.JniZero by name.
# Java never mentions that class, so R8 strips it and Play now aborts the process.
-keep class org.jni_zero.** { *; }
-dontwarn org.jni_zero.**
# BouncyCastle is reached by reflection for its key factories.
-keep class org.bouncycastle.** { *; }
-dontwarn org.bouncycastle.**
-dontwarn okhttp3.**
-dontwarn okio.**
