plugins {
    id("com.android.application") version "8.7.3"
    id("org.jetbrains.kotlin.android") version "2.0.21"
    id("org.jetbrains.kotlin.plugin.compose") version "2.0.21"
}

android {
    // Temporary: local alpha APK only.
    lint {
        disable += "ExpiredTargetSdkVersion"
    }
    namespace = "com.example.kletb"
    compileSdk = 35
    buildToolsVersion = "35.0.0"
    defaultConfig {
        applicationId = "org.pleta.conmi.preview"
        minSdk = 24
        targetSdk = 32
        versionCode = 14
        versionName = "0.9-compose-alpha"
    }
    sourceSets.getByName("main") {
        java.srcDir("../src")
        res.srcDir("../res")
        assets.srcDir("../assets")
        manifest.srcFile("../AndroidManifest.xml")
    }
    buildFeatures { compose = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
}
kotlin { jvmToolchain(17) }
dependencies {
    implementation(platform("androidx.compose:compose-bom:2024.10.01"))
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-core")
    implementation("androidx.activity:activity-compose:1.9.3")
}