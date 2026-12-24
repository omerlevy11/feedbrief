import { StatusBar } from 'expo-status-bar';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, Linking, StyleSheet, View } from 'react-native';

import { createClient, type Story } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { TodayScreen } from './src/TodayScreen';
import { clearSettings, loadSettings, saveSettings, type Settings } from './src/settings';

async function check(serverUrl: string, token: string) {
  await createClient({ baseUrl: serverUrl, token }).getTopics();
}

export default function App() {
  // undefined while the saved settings load; null when there are none.
  const [settings, setSettings] = useState<Settings | null | undefined>(undefined);

  const client = useMemo(
    () => (settings ? createClient({ baseUrl: settings.serverUrl, token: settings.token }) : null),
    [settings],
  );

  useEffect(() => {
    loadSettings().then(setSettings, () => setSettings(null));
  }, []);

  async function connected(s: Settings) {
    await saveSettings(s);
    setSettings(s);
  }

  async function disconnect() {
    await clearSettings();
    setSettings(null);
  }

  let body;
  if (settings === undefined) {
    body = <ActivityIndicator style={styles.center} />;
  } else if (settings === null) {
    body = <ConnectScreen check={check} onConnected={connected} />;
  } else if (client) {
    // Until the story screen lands, a headline opens the article.
    const openStory = (story: Story) => {
      Linking.openURL(story.url);
    };
    body = <TodayScreen client={client} onOpenStory={openStory} onDisconnect={disconnect} />;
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
});
