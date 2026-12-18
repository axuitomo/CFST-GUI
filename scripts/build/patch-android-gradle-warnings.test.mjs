import assert from "node:assert/strict";
import test from "node:test";
import { patchGradle } from "./patch-android-gradle-warnings.mjs";

test("patchGradle injects Google Maven Central GCS mirror idempotently before mavenCentral()", () => {
  const input = [
    "buildscript {",
    "    repositories {",
    "        google()",
    "        mavenCentral()",
    "    }",
    "    dependencies {",
    "        classpath 'com.android.tools.build:gradle:8.13.0'",
    "    }",
    "}",
    "repositories {",
    "    google()",
    "    mavenCentral()",
    "}",
    "",
  ].join("\n");

  const once = patchGradle(input);
  assert.match(
    once,
    /google\(\)\n\s+maven \{\n\s+\/\/ CFST GCS Maven mirror\n\s+url = uri\("https:\/\/maven-central\.storage-download\.googleapis\.com\/maven2\/"\)\n\s+\}\n\s+mavenCentral\(\)/,
  );
  const mirrorCount = (
    once.match(/maven-central\.storage-download\.googleapis\.com\/maven2\//g) || []
  ).length;
  assert.equal(mirrorCount, 2);
  assert.equal(patchGradle(once), once);
});
