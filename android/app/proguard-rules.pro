# Keep Compose, Kotlin coroutines, and AndroidX entry points safe under R8.
-dontwarn java.lang.instrument.**
-dontwarn org.slf4j.**

# Preserve data models accessed via org.json or WebView JS interfaces if any.
-keepattributes *Annotation*,Signature,InnerClasses,EnclosingMethod

# Keep WebView @JavascriptInterface methods intact.
-keepclassmembers class * {
    @android.webkit.JavascriptInterface <methods>;
}

# Keep CameraX / ZXing classes referenced dynamically.
-keep class com.google.zxing.** { *; }
-dontwarn com.google.zxing.**

# Keep WorkManager worker constructors (instantiated by reflection).
-keepclassmembers class * extends androidx.work.ListenableWorker {
    public <init>(android.content.Context, androidx.work.WorkerParameters);
}
