plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.plugin.compose")
}
// The signing key stays outside this folder; build.sh makes it once.
val keys = file(System.getenv("KEYS") ?: (System.getProperty("user.home") + "/.frontarr-signing"))
android {
    namespace = "com.drseussfreak.frontarr"
    compileSdk = 37
    defaultConfig {
        applicationId = "com.drseussfreak.frontarr"
        minSdk = 26
        targetSdk = 36
        versionCode = 56
        // Each release: also set WhatsNew.VERSION and rewrite its items (WhatsNew.kt); a unit test checks it.
        versionName = "0.2.56"
    }
    buildFeatures { compose = true; buildConfig = true }
    signingConfigs {
        create("own") {
            storeFile = keys.resolve("frontarr.p12")
            val pass = keys.resolve("frontarr.pass").takeIf { it.exists() }?.readText()?.trim()
            storePassword = pass
            keyAlias = "frontarr"
            keyPassword = pass
        }
    }
    buildTypes {
        release {
            signingConfig = signingConfigs.getByName("own")
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
        }
    }
    testOptions { unitTests.isReturnDefaultValues = true }
    compileOptions { sourceCompatibility = JavaVersion.VERSION_17; targetCompatibility = JavaVersion.VERSION_17 }
}
dependencies {
    implementation(platform("androidx.compose:compose-bom:2026.09.00"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.activity:activity-compose:1.13.0")
    implementation("io.coil-kt:coil-compose:2.7.0")
    // Checks in with the server when the app is closed.
    implementation("androidx.work:work-runtime-ktx:2.12.0")
    // Chromecast: Google's own library, with our own buttons.
    implementation("com.google.android.gms:play-services-cast-framework:23.0.0")
    implementation("androidx.mediarouter:mediarouter:1.9.1")
    val media = "1.11.1"
    implementation("androidx.media3:media3-exoplayer:$media")
    implementation("androidx.media3:media3-exoplayer-hls:$media")
    implementation("androidx.media3:media3-session:$media")
    implementation("androidx.media3:media3-ui:$media")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
