import { StatusBar } from 'expo-status-bar';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, BackHandler, StyleSheet, View } from 'react-native';

import { createClient, type Story } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { StoryScreen } from './src/StoryScreen';
import { TodayScreen } from './src/TodayScreen';
import { TopicsScreen } from './src/TopicsScreen';
import { clearSettings, loadSettings, loadTopics, saveSettings, saveTopics, type Settings } from './src/settings';

async function check(serverUrl: string, token: string) {
  await createClient({ baseUrl: serverUrl, token }).getTopics();
}

export default function App() {
  // undefined while the saved settings load; null when there are none.
  const [settings, setSettings] = useState<Settings | null | undefined>(undefined);
  const [story, setStory] = useState<Story | null>(null);
  const [topics, setTopics] = useState<string[]>([]);
  const [pickingTopics, setPickingTopics] = useState(false);

  const client = useMemo(
    () => (settings ? createClient({ baseUrl: settings.serverUrl, token: settings.token }) : null),
    [settings],
  );

  useEffect(() => {
    loadTopics().then(setTopics, () => {});
    loadSettings().then(setSettings, () => setSettings(null));
  }, []);

  // Android's back button closes an open story or the topic picker.
  useEffect(() => {
    if (!story && !pickingTopics) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      setStory(null);
      setPickingTopics(false);
      return true;
    });
    return () => sub.remove();
  }, [story, pickingTopics]);

  function changeTopics(t: string[]) {
    setTopics(t);
    saveTopics(t).catch(() => {});
  }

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
    // Today stays mounted under an open story or the picker, so going back
    // doesn't fetch the digest again.
    const covered = story !== null || pickingTopics;
    body = (
      <>
        <View style={covered ? styles.hidden : styles.container}>
          <TodayScreen
            client={client}
            onOpenStory={setStory}
            onDisconnect={disconnect}
            topics={topics}
            onOpenTopics={() => setPickingTopics(true)}
          />
        </View>
        {story ? <StoryScreen story={story} onBack={() => setStory(null)} /> : null}
        {pickingTopics ? (
          <TopicsScreen client={client} selected={topics} onChange={changeTopics} onDone={() => setPickingTopics(false)} />
        ) : null}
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
