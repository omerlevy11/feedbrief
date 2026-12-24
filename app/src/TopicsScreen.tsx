import Ionicons from '@expo/vector-icons/Ionicons';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Switch, Text, View } from 'react-native';

import type { Client, Topic } from './api';
import { errorMessage } from './messages';
import { colors, fonts, topicLook } from './theme';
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
    <ScrollView style={styles.screen} contentContainerStyle={styles.content}>
      <View style={styles.header}>
        <Text style={styles.title}>Topics</Text>
        <Pressable accessibilityRole="button" onPress={onDone} hitSlop={8} style={styles.done}>
          <Text style={styles.doneText}>Done</Text>
        </Pressable>
      </View>
      <Text style={styles.muted}>
        {selected.length ? `Showing ${selected.length} of your topics` : 'Showing all topics'}
      </Text>
      {error ? <Text style={styles.error}>{errorMessage(error)}</Text> : null}
      {!topics && !error ? <ActivityIndicator color={colors.accent} /> : null}
      <View style={styles.list}>
        {topics?.map((t) => {
          const look = topicLook(t.name);
          const on = shown.includes(t.name);
          return (
            <View key={t.name} style={styles.row}>
              <View style={[styles.icon, { backgroundColor: look.color + (on ? '2E' : '14') }]}>
                <Ionicons name={look.icon} size={22} color={on ? look.color : colors.muted} />
              </View>
              <View style={styles.rowText}>
                <Text style={styles.name}>{topicLabel(t.name)}</Text>
                <Text style={styles.muted}>{t.stories} stories</Text>
              </View>
              <Switch
                accessibilityLabel={topicLabel(t.name)}
                value={on}
                disabled={shown.length === 1 && shown[0] === t.name}
                onValueChange={(v) => toggle(t.name, v)}
                trackColor={{ false: colors.raised, true: colors.accent }}
                thumbColor={colors.text}
                // react-native-web colors the thumb of a switch that is on with
                // its own prop.
                {...({ activeThumbColor: colors.text } as object)}
                ios_backgroundColor={colors.raised}
              />
            </View>
          );
        })}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.bg },
  content: { padding: 20, paddingTop: 60, gap: 12 },
  header: { flexDirection: 'row', justifyContent: 'space-between', alignItems: 'center' },
  title: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 40, lineHeight: 46 },
  done: { backgroundColor: colors.accent, borderRadius: 20, paddingVertical: 8, paddingHorizontal: 18 },
  doneText: { color: colors.onAccent, fontFamily: fonts.bold, fontSize: 15 },
  list: { gap: 10, marginTop: 8 },
  row: { flexDirection: 'row', alignItems: 'center', gap: 14, backgroundColor: colors.surface, borderRadius: 16, padding: 14 },
  icon: { width: 44, height: 44, borderRadius: 12, alignItems: 'center', justifyContent: 'center' },
  rowText: { flex: 1, gap: 2 },
  name: { color: colors.text, fontFamily: fonts.bold, fontSize: 17 },
  muted: { color: colors.muted, fontFamily: fonts.body, fontSize: 14 },
  error: { color: colors.error, fontFamily: fonts.body, fontSize: 15 },
});
