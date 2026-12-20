# the gomobile bindings are called from native code by name
-keep class go.** { *; }
-keep class ai.embernet.mobile.** { *; }
-keep class org.opencv.** { *; }
-dontwarn org.opencv.**
