plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

android {
    namespace = "com.simon.youtubereader"
    // Compose 1.13 refuses to compile against an older SDK, so the platform is
    // API 37 minor 1 rather than the bare API 37.0.
    compileSdk = 37
    compileSdkMinor = 1

    defaultConfig {
        applicationId = "com.simon.youtubereader"
        // minSdk 24 keeps every current Android device that can run Material 3
        // Expressive, and no dependency in the catalog asks for more.
        minSdk = 24
        targetSdk = 37
        versionCode = 1
        versionName = "0.1.0-beta.2"
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            // Use the debug keystore for local unsigned release verification so
            // assembleRelease produces an installable APK for size and runtime checks.
            signingConfig = signingConfigs.getByName("debug")
        }
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.extended)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.work.runtime.ktx)
    implementation(libs.reorderable)
    implementation(libs.androidx.camera.camera2)
    implementation(libs.androidx.camera.lifecycle)
    implementation(libs.androidx.camera.view)
    implementation(libs.zxing.core)

    testImplementation(libs.junit)
    // Local JVM tests do not get a real implementation of Android's org.json
    // from android.jar; supply the platform API's reference implementation.
    testImplementation(libs.org.json)

    androidTestImplementation(platform(libs.androidx.compose.bom))
    androidTestImplementation(libs.junit)
    androidTestImplementation(libs.androidx.test.ext.junit)
    androidTestImplementation(libs.androidx.test.runner)
    androidTestImplementation(libs.androidx.compose.ui.test.junit4)
    debugImplementation(libs.androidx.compose.ui.test.manifest)
}
