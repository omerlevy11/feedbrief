import appJson from './app.json';

// The Android build workflow runs `expo prebuild` without prompts, which needs
// a fixed package name. Changing it later makes Android treat the app as a new
// one, so a phone that already has it would need a fresh install.
test('the Android app has a fixed package name', () => {
  expect(appJson.expo.android.package).toBe('com.omerlevy11.feedbrief');
});
