import { Newsreader_400Regular, Newsreader_600SemiBold, Newsreader_700Bold } from '@expo-google-fonts/newsreader';
import { PublicSans_400Regular, PublicSans_500Medium, PublicSans_600SemiBold } from '@expo-google-fonts/public-sans';
import { useFonts } from 'expo-font';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, BackHandler, StyleSheet, View } from 'react-native';

import { createClient, type Story } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { SearchScreen } from './src/SearchScreen';
import { StoryScreen } from './src/StoryScreen';
import { TodayScreen } from './src/TodayScreen';
import { TopicsScreen } from './src/TopicsScreen';
import { colors } from './src/theme';
import { useMorning } from './src/useMorning';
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
  const [searching, setSearching] = useState(false);
  // Until the fonts load (or fail to, and the system fonts stand in).
  const [fontsLoaded, fontError] = useFonts({
    Newsreader_400Regular,
    Newsreader_600SemiBold,
    Newsreader_700Bold,
    PublicSans_400Regular,
    PublicSans_500Medium,
    PublicSans_600SemiBold,
  });

  const client = useMemo(
    () => (settings ? createClient({ baseUrl: settings.serverUrl, token: settings.token }) : null),
    [settings],
  );
  const morning = useMorning(client, topics);

  useEffect(() => {
    loadTopics().then(setTopics, () => {});
    loadSettings().then(setSettings, () => setSettings(null));
  }, []);

  // Android's back button closes an open story, then search or the topic
  // picker.
  useEffect(() => {
    if (!story && !pickingTopics && !searching) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      if (story) {
        setStory(null);
      } else {
        setPickingTopics(false);
        setSearching(false);
      }
      return true;
    });
    return () => sub.remove();
  }, [story, pickingTopics, searching]);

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
    setSearching(false);
    setSettings(null);
  }

  let body;
  if (settings === undefined || !(fontsLoaded || fontError)) {
    body = <ActivityIndicator style={styles.center} color={colors.accent} />;
  } else if (settings === null) {
    body = <ConnectScreen check={check} onConnected={connected} />;
  } else if (client) {
    // Today and search stay mounted under an open story or the picker, so
    // going back doesn't fetch again or lose the search.
    const covered = story !== null || pickingTopics || searching;
    body = (
      <>
        <View style={covered ? styles.hidden : styles.container}>
          <TodayScreen
            client={client}
            onOpenStory={setStory}
            onDisconnect={disconnect}
            topics={topics}
            onOpenTopics={() => setPickingTopics(true)}
            onOpenSearch={() => setSearching(true)}
          />
        </View>
        {searching ? (
          <View style={story ? styles.hidden : styles.container}>
            <SearchScreen client={client} onOpenStory={setStory} onBack={() => setSearching(false)} />
          </View>
        ) : null}
        {story ? <StoryScreen story={story} onBack={() => setStory(null)} /> : null}
        {pickingTopics ? (
          <TopicsScreen
            client={client}
            selected={topics}
            onChange={changeTopics}
            onDone={() => setPickingTopics(false)}
            morning={morning}
          />
        ) : null}
      </>
    );
  }

  return (
    <View style={styles.container}>
      {body}
      <StatusBar style="light" />
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: colors.bg },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center' },
  hidden: { display: 'none' },
});
