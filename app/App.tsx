import { Newsreader_400Regular, Newsreader_600SemiBold, Newsreader_700Bold } from '@expo-google-fonts/newsreader';
import { PublicSans_400Regular, PublicSans_500Medium, PublicSans_600SemiBold } from '@expo-google-fonts/public-sans';
import { useFonts } from 'expo-font';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useMemo, useState } from 'react';
import { ActivityIndicator, BackHandler, StyleSheet, View } from 'react-native';

import { createClient, type Digest, type Story } from './src/api';
import { ConnectScreen } from './src/ConnectScreen';
import { loadCachedDigest, storeCachedDigest } from './src/digestCache';
import { loadHistory, remember, saveHistory, type History } from './src/history';
import { loadSaved, storeSaved, toggleSaved } from './src/saved';
import { SavedScreen } from './src/SavedScreen';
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
  const [showingSaved, setShowingSaved] = useState(false);
  // undefined while it loads.
  const [saved, setSaved] = useState<Story[] | undefined>(undefined);
  // The last digest loaded, shown while Today fetches; undefined while it loads.
  const [cached, setCached] = useState<Digest | null | undefined>(undefined);
  // undefined while it loads. seenBefore is what earlier visits showed, kept
  // from app start so a refresh doesn't clear the New marks.
  const [history, setHistory] = useState<History | undefined>(undefined);
  const [seenBefore, setSeenBefore] = useState<string[] | null>(null);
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
    // The last digest needs the topics it was loaded with.
    loadTopics()
      .catch(() => [] as string[])
      .then((t) => {
        setTopics(t);
        return loadCachedDigest(t);
      })
      .then(setCached, () => setCached(null));
    loadSaved().then(setSaved, () => setSaved([]));
    loadHistory().then(
      (h) => {
        setHistory(h);
        setSeenBefore(h.seen);
      },
      () => setHistory({ seen: null, read: [] }),
    );
    loadSettings().then(setSettings, () => setSettings(null));
  }, []);

  // Android's back button closes an open story, then search, saved stories
  // or the topic picker.
  useEffect(() => {
    if (!story && !pickingTopics && !searching && !showingSaved) return;
    const sub = BackHandler.addEventListener('hardwareBackPress', () => {
      if (story) {
        setStory(null);
      } else {
        setPickingTopics(false);
        setSearching(false);
        setShowingSaved(false);
      }
      return true;
    });
    return () => sub.remove();
  }, [story, pickingTopics, searching, showingSaved]);

  function updateHistory(change: (h: History) => History) {
    setHistory((h) => {
      const next = change(h ?? { seen: null, read: [] });
      saveHistory(next).catch(() => {});
      return next;
    });
  }

  function openStory(s: Story) {
    updateHistory((h) => ({ ...h, read: remember(h.read, [s.id]) }));
    setStory(s);
  }

  function toggleSave(s: Story) {
    setSaved((list) => {
      const next = toggleSaved(list ?? [], s);
      storeSaved(next).catch(() => {});
      return next;
    });
  }

  const marks = useMemo(
    () => ({
      seenBefore,
      read: new Set(history?.read ?? []),
      onShown: (ids: string[]) => updateHistory((h) => ({ ...h, seen: remember(h.seen ?? [], ids) })),
    }),
    [seenBefore, history],
  );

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
    setShowingSaved(false);
    setSettings(null);
  }

  let body;
  if (settings === undefined || history === undefined || saved === undefined || cached === undefined || !(fontsLoaded || fontError)) {
    body = <ActivityIndicator style={styles.center} color={colors.accent} />;
  } else if (settings === null) {
    body = <ConnectScreen check={check} onConnected={connected} />;
  } else if (client) {
    // Today and search stay mounted under an open story or the picker, so
    // going back doesn't fetch again or lose the search.
    const covered = story !== null || pickingTopics || searching || showingSaved;
    body = (
      <>
        <View style={covered ? styles.hidden : styles.container}>
          <TodayScreen
            client={client}
            cached={cached}
            onLoaded={(d) => storeCachedDigest(topics, d).catch(() => {})}
            onOpenStory={openStory}
            onDisconnect={disconnect}
            topics={topics}
            onOpenTopics={() => setPickingTopics(true)}
            onOpenSearch={() => setSearching(true)}
            onOpenSaved={() => setShowingSaved(true)}
            marks={marks}
          />
        </View>
        {searching ? (
          <View style={story ? styles.hidden : styles.container}>
            <SearchScreen client={client} onOpenStory={openStory} onBack={() => setSearching(false)} />
          </View>
        ) : null}
        {showingSaved ? (
          <View style={story ? styles.hidden : styles.container}>
            <SavedScreen stories={saved} onOpenStory={openStory} onBack={() => setShowingSaved(false)} />
          </View>
        ) : null}
        {story ? (
          <StoryScreen
            story={story}
            onBack={() => setStory(null)}
            saved={saved.some((s) => s.id === story.id)}
            onToggleSave={() => toggleSave(story)}
          />
        ) : null}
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
