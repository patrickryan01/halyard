plugins {
    id("com.android.application")
    id("org.jetbrains.kotlin.android")
    id("org.jetbrains.kotlin.plugin.compose")
}

fun prop(name: String, default: String) = (project.findProperty(name) as String?) ?: default

android {
    namespace = "ai.embernet.halyard"
    compileSdk = 36

    defaultConfig {
        applicationId = "ai.embernet.halyard"
        minSdk = 28
        targetSdk = 36
        versionCode = prop("halyardVersionCode", "1").toInt()
        versionName = prop("halyardVersionName", "1.0.0")
        ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a", "x86_64") }
    }

    signingConfigs {
        create("release") {
            val ks = System.getenv("HALYARD_ANDROID_KEYSTORE")
            if (ks != null) {
                storeFile = file(ks)
                storePassword = System.getenv("HALYARD_ANDROID_KEYSTORE_PASSWORD")
                keyAlias = System.getenv("HALYARD_ANDROID_KEY_ALIAS") ?: "halyard-upload"
                keyPassword = System.getenv("HALYARD_ANDROID_KEYSTORE_PASSWORD")
            }
        }
    }
    buildTypes {
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            if (System.getenv("HALYARD_ANDROID_KEYSTORE") != null) signingConfig = signingConfigs.getByName("release")
        }
    }
    buildFeatures { compose = true; buildConfig = true }
    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }
    kotlinOptions { jvmTarget = "17" }
    packaging { jniLibs { useLegacyPackaging = false } }
    testOptions { unitTests.isReturnDefaultValues = true }
    lint {
        abortOnError = true
        disable += setOf("MissingTranslation", "ExtraTranslation", "GradleDependency", "NewerVersionAvailable", "IconLauncherShape", "SetTextI18n")
    }
    // the desktop's own word lists are the phone's: one catalog, 13 languages
    sourceSets["main"].assets.srcDir(layout.buildDirectory.dir("generated/i18n"))
}

val copyI18n by tasks.registering(Copy::class) {
    from(rootProject.file("../ui/web/i18n")) { include("*.json"); exclude("keys.json"); into("i18n") }
    into(layout.buildDirectory.dir("generated/i18n"))
}
tasks.matching { it.name.startsWith("merge") && it.name.endsWith("Assets") }.configureEach { dependsOn(copyI18n) }

dependencies {
    implementation(files("../core/halyardcore.aar"))
    val bom = platform("androidx.compose:compose-bom:2025.02.00")
    implementation(bom)
    implementation("androidx.activity:activity-compose:1.10.0")
    implementation("androidx.compose.foundation:foundation")
    implementation("androidx.compose.material3:material3")
    implementation("androidx.compose.material:material-icons-extended")
    implementation("androidx.compose.ui:ui")
    implementation("androidx.compose.ui:ui-graphics")
    implementation("androidx.core:core-ktx:1.15.0")
    implementation("androidx.browser:browser:1.8.0")
    implementation("androidx.lifecycle:lifecycle-runtime-ktx:2.8.7")
    implementation("androidx.window:window:1.3.0")
    implementation("org.jetbrains.kotlinx:kotlinx-coroutines-android:1.9.0")
    val camerax = "1.4.1"
    implementation("androidx.camera:camera-core:$camerax")
    implementation("androidx.camera:camera-camera2:$camerax")
    implementation("androidx.camera:camera-lifecycle:$camerax")
    implementation("androidx.camera:camera-view:$camerax")
    implementation("org.opencv:opencv:4.12.0")
    testImplementation("junit:junit:4.13.2")
    testImplementation("org.json:json:20240303")
}
