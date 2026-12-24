import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, RefreshControl, SectionList, StyleSheet, Text, View } from 'react-native';

import { ApiError, type Client, type Digest, type Story } from './api';
import { errorMessage } from './messages';
import { topicLabel } from './topicName';

type Props = {
  client: Client;
  onOpenStory: (story: Story) => void;
  onDisconnect: () => void;
  // The chosen topics; empty means all.
  topics: string[];
  onOpenTopics: () => void;
};

type Section = { title: string; data: Story[] };

const OTHER = 'Other';

// groupByTopic keeps the server's ranking inside each topic and orders
// topics by their best story, with uncategorized stories last.
export function groupByTopic(stories: Story[]): Section[] {
  const sections = new Map<string, Story[]>();
  for (const s of stories) {
    const title = s.category ? topicLabel(s.category) : OTHER;
    sections.set(title, [...(sections.get(title) ?? []), s]);
  }
  const list = [...sections].map(([title, data]) => ({ title, data }));
  return [...list.filter((s) => s.title !== OTHER), ...list.filter((s) => s.title === OTHER)];
}

export function TodayScreen({ client, onOpenStory, onDisconnect, topics, onOpenTopics }: Props) {
  const [digest, setDigest] = useState<Digest | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);

  // Bumped to fetch again (pull to refresh, Try again).
  const [attempt, setAttempt] = useState(0);

  // A string, so a new array with the same topics doesn't fetch again.
  const topicKey = topics.join(',');

  useEffect(() => {
    let current = true;
    client
      .getDigest(topicKey ? topicKey.split(',') : [])
      .then(
        (d) => {
          if (!current) return;
          setDigest(d);
          setError(null);
        },
        (e: unknown) => {
          if (current) setError(e);
        },
      )
      .finally(() => {
        if (current) setLoading(false);
      });
    return () => {
      current = false;
    };
  }, [client, attempt, topicKey]);

  const load = () => {
    setLoading(true);
    setAttempt((n) => n + 1);
  };

  if (!digest && loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator />
        <Text style={styles.muted}>Getting the news. A sleeping server takes about a minute to wake.</Text>
      </View>
    );
  }

  if (!digest) {
    const badToken = error instanceof ApiError && error.kind === 'unauthorized';
    return (
      <View style={styles.center}>
        <Text style={styles.error}>{errorMessage(error)}</Text>
        <Pressable accessibilityRole="button" onPress={load}>
          <Text style={styles.link}>Try again</Text>
        </Pressable>
        {badToken ? (
          <Pressable accessibilityRole="button" onPress={onDisconnect}>
            <Text style={styles.link}>Disconnect</Text>
          </Pressable>
        ) : null}
      </View>
    );
  }

  return (
    <SectionList
      sections={groupByTopic(digest.stories)}
      keyExtractor={(s) => s.id}
      refreshControl={<RefreshControl refreshing={loading} onRefresh={load} />}
      ListHeaderComponent={
        <View style={styles.header}>
          <View style={styles.titleRow}>
            <Text style={styles.title}>Today</Text>
            <Pressable accessibilityRole="button" onPress={onOpenTopics} hitSlop={12}>
              <Text style={styles.link}>Topics</Text>
            </Pressable>
          </View>
          <Text style={styles.muted}>Updated {new Date(digest.updatedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</Text>
          {error ? <Text style={styles.error}>{errorMessage(error)}</Text> : null}
          {digest.failedFeeds.length ? (
            <Text style={styles.muted}>Couldn&apos;t fetch: {digest.failedFeeds.join(', ')}</Text>
          ) : null}
        </View>
      }
      renderSectionHeader={({ section }) => (
        <Text accessibilityRole="header" style={styles.section}>
          {section.title}
        </Text>
      )}
      renderItem={({ item }) => (
        <Pressable onPress={() => onOpenStory(item)} style={styles.item}>
          <Text style={styles.headline}>{item.title}</Text>
          <Text style={styles.muted}>{item.source}</Text>
          {item.confirmedBy > 1 ? <Text style={styles.confirmed}>Confirmed by {item.confirmedBy} outlets</Text> : null}
        </Pressable>
      )}
      ListEmptyComponent={<Text style={[styles.muted, styles.empty]}>No stories right now.</Text>}
      stickySectionHeadersEnabled={false}
    />
  );
}

const styles = StyleSheet.create({
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 24, gap: 12 },
  header: { padding: 16, paddingTop: 56, gap: 4 },
  titleRow: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  title: { fontSize: 28, fontWeight: '700' },
  section: { fontSize: 18, fontWeight: '600', paddingHorizontal: 16, paddingTop: 16, paddingBottom: 4 },
  item: { paddingHorizontal: 16, paddingVertical: 10, gap: 2 },
  headline: { fontSize: 16, fontWeight: '500' },
  muted: { color: '#666' },
  confirmed: { color: '#1b5e20', fontSize: 13 },
  error: { color: '#b00020', textAlign: 'center' },
  link: { color: '#0a58ca', fontSize: 16 },
  empty: { padding: 16 },
});
