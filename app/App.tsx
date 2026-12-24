import { StatusBar } from 'expo-status-bar';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, BackHandler, StyleSheet, View } from 'react-native';

import { createClient, type Story } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { StoryScreen } from './src/StoryScreen';
import { TodayScreen } from './src/TodayScreen';
import { clearSettings, loadSettings, saveSettings, type Settings } from './src/settings';

async function check(serverUrl: string, token: string) {
  await createClient({ baseUrl: serverUrl, token }).getTopics();
}

export default function App() {
  // undefined while the saved settings load; null when there are none.
  const [settings, setSettings] = useState<Settings | null | undefined>(undefined);
  const [story, setStory] = useState<Story | null>(null);

  const client = useMemo(
    () => (settings ? createClient({ baseUrl: settings.serverUrl, token: settings.token }) : null),
    [settings],
  );

  useEffect(() => {
    loadSettings().then(setSettings, () => setSettings(null));
  }, []);

  // Android's back button closes an open story.
  useEffect(() => {
    if (!story) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      setStory(null);
      return true;
    });
    return () => sub.remove();
  }, [story]);

  async function connected(s: Settings) {
    await saveSettings(s);
    setSettings(s);
  }

  async function disconnect() {
    await clearSettings();
    setStory(null);
    setSettings(null);
  }

  let body;
  if (settings === undefined) {
    body = <ActivityIndicator style={styles.center} />;
  } else if (settings === null) {
    body = <ConnectScreen check={check} onConnected={connected} />;
  } else if (client) {
    // Today stays mounted under an open story, so going back doesn't fetch
    // the digest again.
    body = (
      <>
        <View style={story ? styles.hidden : styles.container}>
          <TodayScreen client={client} onOpenStory={setStory} onDisconnect={disconnect} />
        </View>
        {story ? <StoryScreen story={story} onBack={() => setStory(null)} /> : null}
      </>
    );
  }

  return (
    <View style={styles.container}>
      {body}
      <StatusBar style="auto" />
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: '#fff' },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  hidden: { display: 'none' },
});
