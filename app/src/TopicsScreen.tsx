import Ionicons from '@expo/vector-icons/Ionicons';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Switch, Text, View } from 'react-native';

import type { Client, Topic } from './api';
import { errorMessage } from './messages';
import type { PushStatus } from './push';
import { colors, fonts, topicLook } from './theme';
import { topicLabel } from './topicName';

// The morning notification's switch; status null while it loads.
export type Morning = {
  status: PushStatus | null;
  busy: boolean;
  error: string | null;
  onChange: (on: boolean) => void;
  onTest: () => void;
  // This device's setup code, once it is subscribed; see useMorning.
  setupCode: string | null;
  copy: 'copied' | 'failed' | null;
  onCopyCode: () => void;
};

type Props = {
  morning?: Morning;
  client: Client;
  // The chosen topics; empty means all.
  selected: string[];
  onChange: (topics: string[]) => void;
  onDone: () => void;
};

export function TopicsScreen({ client, selected, onChange, onDone, morning }: Props) {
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
      {morning && morning.status !== 'unsupported' ? <MorningRow morning={morning} /> : null}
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

function MorningRow({ morning }: { morning: Morning }) {
  const { status, busy } = morning;
  let note: string | null = null;
  if (status === 'needs-home-screen') {
    note = 'To get it on your iPhone, open this site in Safari, tap Share, then Add to Home Screen, and open feedbrief from there.';
  } else if (status === 'blocked') {
    note = 'Notifications are off for feedbrief. Turn them on in Settings > Notifications > feedbrief.';
  }
  const canSwitch = status === 'on' || status === 'off';
  return (
    <View style={styles.morning}>
      <View style={styles.row}>
        <View style={[styles.icon, { backgroundColor: colors.accent + '2E' }]}>
          <Ionicons name="notifications-outline" size={22} color={colors.accent} />
        </View>
        <View style={styles.rowText}>
          <Text style={styles.name}>Morning headlines</Text>
          <Text style={styles.muted}>Your top 3 stories at 7:00 every morning.</Text>
        </View>
        {canSwitch ? (
          <Switch
            accessibilityLabel="Morning headlines"
            value={status === 'on'}
            disabled={busy}
            onValueChange={morning.onChange}
            trackColor={{ false: colors.raised, true: colors.accent }}
            thumbColor={colors.text}
            {...({ activeThumbColor: colors.text } as object)}
            ios_backgroundColor={colors.raised}
          />
        ) : status === null ? (
          <ActivityIndicator color={colors.accent} />
        ) : null}
      </View>
      {note ? <Text style={styles.muted}>{note}</Text> : null}
      {status === 'on' ? (
        <Pressable accessibilityRole="button" onPress={morning.onTest} disabled={busy} hitSlop={8} style={styles.test}>
          <Text style={styles.testText}>Send a test now</Text>
        </Pressable>
      ) : null}
      {status === 'on' && morning.setupCode ? (
        <>
          <Pressable accessibilityRole="button" onPress={morning.onCopyCode} hitSlop={8} style={styles.test}>
            <Text style={styles.testText}>Copy setup code</Text>
          </Pressable>
          <Text style={styles.muted}>
            {morning.copy === 'copied' ? 'Copied. ' : ''}
            To keep this phone subscribed when the server restarts, paste the code in Render: the feedbrief service, Environment,
            variable FEEDBRIEF_PUSH_DEVICES. For a second device, add its code after a space.
          </Text>
          {morning.copy === 'failed' ? (
            <Text selectable style={styles.code}>
              {morning.setupCode}
            </Text>
          ) : null}
        </>
      ) : null}
      {morning.error ? <Text style={styles.error}>{morning.error}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  morning: { gap: 10, marginTop: 8 },
  test: { alignSelf: 'flex-start', borderColor: colors.accent, borderWidth: 1, borderRadius: 20, paddingVertical: 8, paddingHorizontal: 16 },
  code: { color: colors.text, fontFamily: fonts.body, fontSize: 12, backgroundColor: colors.surface, borderRadius: 8, padding: 10 },
  testText: { color: colors.accent, fontFamily: fonts.bold, fontSize: 15 },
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
