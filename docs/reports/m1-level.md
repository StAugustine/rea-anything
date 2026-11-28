> 模型输出原文（deepseek/deepseek-v4.1-flash 经 dsh + rea），未经人工核对，仅作 M1 留档。样本：F-Droid `org.woheller69.level` 3.5，sha256 `fbe2fa19b05adc4d1335f7a2456c138b8483b643746c45dee6c6fb14ca7a6db8`。

# Static Analysis Report — org.woheller69.level (Level, v3.5)

## Identity
- Package `org.woheller69.level`, versionName **3.5**, versionCode **35**, minSdk 15 / targetSdk 35; 1092 classes, 459 resources — `inspect_android_package`.
- APK SHA-256 `fbe2fa19b05adc4d1335f7a2456c138b8483b643746c45dee6c6fb14ca7a6db8`; signatures were **not** verified (package-inspection limitations).
- APK name (`level_35.apk`) and the in-code About action pointing to `https://github.com/woheller69/level` identify it as the open-source "Level" bubble-level/surface-level app — `Level.onOptionsItemSelected`.
- App-specific code (excluding androidx/libraries): `Level`, `SettingsActivity`, `SettingsFragment`, `LevelApp`, `orientation.{Orientation, OrientationListener, OrientationProvider}`, `painter.LevelPainter`, `view.{LevelView, RulerView, VerticalSeekBar}`, `util.{PrefKeys, PreferenceHelper}`, plus the `org.woheller69.freeDroidWarn` helper — `search_android_classes("org.woheller69")`.

## Permissions and components
- Only two manifest permissions: `android.permission.WAKE_LOCK` and the generated `org.woheller69.level.DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION` (androidx internal). Notably **no INTERNET, no camera, no location, no storage permission** — `inspect_android_package`.
- Launcher activity `org.woheller69.level.Level`, exported, `MAIN`/`LAUNCHER` filter — `inspect_android_package`.
- Second activity `org.woheller69.level.SettingsActivity`, not exported, no intent filter — `inspect_android_package`; it is launched only from the in-app options menu via an explicit `Intent` — `Level.onOptionsItemSelected`.
- One non-exported provider `androidx.startup.InitializationProvider` with EmojiCompat and ProcessLifecycle initializers (library boilerplate) — `inspect_android_package`.
- `Level.onCreate` calls `getWindow().addFlags(128)` (`FLAG_KEEP_SCREEN_ON`), consistent with the `WAKE_LOCK`-class use of keeping the screen on while measuring.

## Architecture
- **`Level` (main Activity, UI/orchestration)**: sets `R.layout.main`, resolves `LevelView`, creates a `SoundPool` and loads `R.raw.bip`, reads `bip_rate`, shows the FreeDroidWarn upgrade notice, and calls `FreeDroidWarn.showWarningOnUpgrade(this, 35)` — `Level.onCreate`. It holds the `OrientationProvider`, `LevelView`, optional `RulerView` and calibration `VerticalSeekBar`s — `Level` fields.
- **`Level.onOrientationChanged(Orientation, pitch, roll, balance)`**: receives sensor-derived angles, optionally plays the beep when `orientation.isLevel(...)` returns true and the rate limit elapsed, then forwards angles to `LevelView` — `Level.onOrientationChanged`.
- **`orientation.OrientationProvider`**: singleton (`getInstance(Context)`), registered as a `SensorEventListener`; owns `SensorManager`, `sensor`, `LOC/MAG/R/outR/I` rotation matrices, per-`Orientation` calibrated arrays, and `minStep`/`refValues` noise tracking — `OrientationProvider` fields/methods.
- **`orientation.Orientation` / `OrientationListener`**: enum of physical postures (TOP/BOTTOM/LEFT/RIGHT/LANDING, seen as `Orientation.TOP` etc.) and the callback interface with `onOrientationChanged` / `onCalibrationSaved` / `onCalibrationReset` — `OrientationProvider.onSensorChanged`, `Level.onCalibrationSaved`.
- **`painter.LevelPainter`**: rendering/physics engine driven from a `SurfaceHolder` + `Handler`. `run()` calls `updatePhysics()`, locks the canvas, draws, unlocks/posts, then re-posts itself with `postDelayed` using `frameRate` — i.e. a self-scheduled ~fixed-FPS render loop — `LevelPainter.run` (Smali fallback).
- **`view.LevelView` / `RulerView` / `VerticalSeekBar`**: custom surface view hosting the painter bubble physics (`viscosityValue`, `speedX/speedY`, `posX/posY`), the on-screen ruler drawing, and a vertical seek bar used for ruler calibration — `LevelPainter` fields, `Level.onOptionsItemSelected`.
- **`SettingsActivity` / `SettingsFragment`**: androidx `PreferenceFragmentCompat`-style settings (`onCreatePreferences`) with dynamic summaries via lambdas — `SettingsFragment.onCreatePreferences`, `SettingsFragment` methods.
- **`util.PreferenceHelper` / `PrefKeys`**: typed accessors over default `SharedPreferences` (display type, sound, angle display, orientation lock, viscosity, offset angle) — `PreferenceHelper` methods, `PreferenceHelper.initPrefs`.

## Notable behavior
- **Sensors**: only sensor type `1` (`Sensor.TYPE_ACCELEROMETER`) is requested — `OrientationProvider.getRequiredSensors` returns `Collections.singletonList(1)`. `onSensorChanged` builds a rotation matrix with `SensorManager.getRotationMatrix(R, I, values, MAG)` (a fixed/constant `MAG` reference vector rather than a live magnetometer), remaps coordinates per display orientation, computes pitch/roll via `getOrientation`, and derives a third "balance" angle from `asin(R[8]/sqrt(R[8]²+R[9]²))` — `OrientationProvider.onSensorChanged`. So the "level" is accelerometer-only, not a full 3-DOF orientation solution.
- **Orientation state machine**: pitch in (−135°, −45°) → `TOP`; pitch in (45°, 135°) → `BOTTOM`; otherwise roll > 45° → `RIGHT`, roll < −45° → `LEFT`, else `LANDING` (device flat) — `OrientationProvider.onSensorChanged`. Locking (`setLocked`) freezes the last orientation.
- **Calibration**: while `calibrating`, the next sensor event is stored to `SharedPreferences` as `pitch./roll./balance.<Orientation>` and mirrored into the calibrated arrays; otherwise each reading is offset by the stored calibration — `OrientationProvider.onSensorChanged`. Reset/confirm is triggered from the Calibrate dialog — `Level.onOptionsItemSelected` (lambda targets `onCalibrationSaved`/`onCalibrationReset`).
- **Storage**: all persistence is local `SharedPreferences` — calibration (`getPreferences(0)`, keys `pitch.<orient>` etc. — `OrientationProvider.onSensorChanged`), ruler calibration (`pref_rulercal`, `pref_rulercoarsecal` — `Level.onOptionsItemSelected`), and app settings via `PreferenceManager.getDefaultSharedPreferences` — `PreferenceHelper.initPrefs`. No files, databases, or external storage APIs observed in the inspected paths.
- **Network**: none. The manifest declares no `INTERNET` permission and no networking classes appeared among app code; the only external interaction is an `ACTION_VIEW` intent to the project's GitHub page on "About" — `inspect_android_package`, `Level.onOptionsItemSelected`. (Absence of networking beyond inspected code is not proven exhaustively.)
- **Audio**: `SoundPool` with `USAGE_ASSISTANCE_SONIFICATION` (usage 6), volume scaled to the current music-stream ratio, rate-limited by `bip_rate` — `Level.onCreate`, `Level.onOrientationChanged`.
- **Ruler mode**: `showRuler(true)` injects `RulerView` plus fine/coarse `VerticalSeekBar`s and a reset button into the main layout, persisting calibration progress on each change — `Level.onOptionsItemSelected`.

## Limitations
- All findings are static decompiler observations; the APK was never executed, and runtime behavior, dynamic dispatch, and reflection are not established (`inspect_android_package`/class/method limitations).
- Signatures were not verified, so authorship/authenticity of the artifact is unconfirmed.
- `LevelPainter.run` decompiled only to Smali ("Code decompiled incorrectly"), so the render-loop description is based on bytecode, not Java source; `updatePhysics`/`doDraw` were not individually inspected.
- Only classes in `org.woheller69` were inventoried; the 1000+ bundled androidx/library classes and native/resource contents were not audited, so the absence of networking, telemetry, or hidden components is supported only by the manifest permission set and the inspected app classes.
- `LevelView`, `RulerView`, `VerticalSeekBar`, `SettingsActivity`, `LevelApp`, and `PrefKeys` were identified by name/fields/method summaries only — their method bodies were not decompiled.
