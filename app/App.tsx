import { StatusBar } from 'expo-status-bar';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from 'react-native';

import { createClient } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { clearSettings, loadSettings, saveSettings, type Settings } from './src/settings';

async function check(serverUrl: string, token: string) {
  await createClient({ baseUrl: serverUrl, token }).getTopics();
}

export default function App() {
  // undefined while the saved settings load; null when there are none.
  const [settings, setSettings] = useState<Settings | null | undefined>(undefined);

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
  } else {
    // Placeholder until the Today screen lands.
    body = (
      <View style={[styles.center, styles.connected]}>
        <Text style={styles.title}>feedbrief</Text>
        <Text>Connected to {settings.serverUrl}</Text>
        <Pressable accessibilityRole="button" onPress={disconnect}>
          <Text style={styles.link}>Disconnect</Text>
        </Pressable>
      </View>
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
  connected: { gap: 12 },
  title: { fontSize: 22, fontWeight: '600' },
  link: { color: '#0a58ca', fontSize: 16 },
});
