import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Switch, Text, View } from 'react-native';

import type { Client, Topic } from './api';
import { errorMessage } from './messages';
import { topicLabel } from './topicName';

type Props = {
  client: Client;
  // The chosen topics; empty means all.
  selected: string[];
  onChange: (topics: string[]) => void;
  onDone: () => void;
};

export function TopicsScreen({ client, selected, onChange, onDone }: Props) {
  const [topics, setTopics] = useState<Topic[] | null>(null);
  const [error, setError] = useState<unknown>(null);

  useEffect(() => {
    let current = true;
    client.getTopics().then(
      (t) => current && setTopics(t),
      (e: unknown) => current && setError(e),
    );
    return () => {
      current = false;
    };
  }, [client]);

  const names = topics?.map((t) => t.name) ?? [];
  // What Today shows: the chosen topics, or every topic when none are chosen.
  const shown = selected.length ? selected : names;

  function toggle(name: string, on: boolean) {
    const next = on ? [...shown, name] : shown.filter((t) => t !== name);
    // Choosing every topic is the same as choosing none: all, including
    // topics the server adds later.
    onChange(names.every((n) => next.includes(n)) ? [] : next);
  }

  return (
    <ScrollView contentContainerStyle={styles.container}>
      <View style={styles.header}>
        <Text style={styles.title}>Topics</Text>
        <Pressable accessibilityRole="button" onPress={onDone} hitSlop={12}>
          <Text style={styles.link}>Done</Text>
        </Pressable>
      </View>
      <Text style={styles.muted}>
        {selected.length ? `Showing ${selected.length} of your topics` : 'Showing all topics'}
      </Text>
      {error ? <Text style={styles.error}>{errorMessage(error)}</Text> : null}
      {!topics && !error ? <ActivityIndicator /> : null}
      {topics?.map((t) => (
        <View key={t.name} style={styles.row}>
          <View>
            <Text style={styles.name}>{topicLabel(t.name)}</Text>
            <Text style={styles.muted}>{t.stories} stories</Text>
          </View>
          <Switch
            accessibilityLabel={topicLabel(t.name)}
            value={shown.includes(t.name)}
            disabled={shown.length === 1 && shown[0] === t.name}
            onValueChange={(on) => toggle(t.name, on)}
          />
        </View>
      ))}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: { padding: 16, paddingTop: 56, gap: 12, backgroundColor: '#fff' },
  header: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  title: { fontSize: 28, fontWeight: '700' },
  row: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center', paddingVertical: 6 },
  name: { fontSize: 17 },
  muted: { color: '#666' },
  error: { color: '#b00020' },
  link: { color: '#0a58ca', fontSize: 16 },
});
