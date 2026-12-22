// repo.maven.apache.org answers a shared CI runner with HTTP 429 Too Many Requests now and then (the debug-apk run on 3431fda3 failed on junit and org.json that
// way), so Google's mirror of Maven Central, which serves the same artifacts, is asked first and mavenCentral stays as the fallback.
pluginManagement {
    repositories { google(); maven(url = "https://maven-central.storage-download.googleapis.com/maven2/"); mavenCentral(); gradlePluginPortal() }
}
val centralMirror = "https://maven-central.storage-download.googleapis.com/maven2/"
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories { google(); maven(url = centralMirror); mavenCentral() }
}
rootProject.name = "halyard-android"
include(":app", ":pdftools")
