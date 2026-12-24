import * as Clipboard from 'expo-clipboard';
import { useState } from 'react';
import { Linking, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import type { Story } from './api';

// Ground News documents no link format for its search, only pasting an
// article link into the search bar (help.ground.news, "How to Search for
// Articles"). So the app copies the link and opens the site.
const GROUND_NEWS = 'https://ground.news/';

type Props = { story: Story; onBack: () => void };

export function StoryScreen({ story, onBack }: Props) {
  const [copied, setCopied] = useState(false);

  async function compare() {
    await Clipboard.setStringAsync(story.url);
    setCopied(true);
    await Linking.openURL(GROUND_NEWS);
  }

  return (
    <ScrollView contentContainerStyle={styles.container}>
      <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={onBack} hitSlop={12}>
        <Text style={styles.link}>‹ Today</Text>
      </Pressable>
      <Text style={styles.title}>{story.title}</Text>
      <Text style={styles.muted}>
        {story.source}
        {story.publishedAt
          ? ` · ${new Date(story.publishedAt).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })}`
          : ''}
      </Text>
      {story.confirmedBy > 1 ? <Text style={styles.confirmed}>Confirmed by {story.confirmedBy} outlets</Text> : null}
      {story.summary ? <Text style={styles.body}>{story.summary}</Text> : null}

      <Pressable accessibilityRole="link" onPress={() => Linking.openURL(story.url)} style={styles.button}>
        <Text style={styles.buttonText}>Read on {story.source}</Text>
      </Pressable>

      {story.alsoReportedBy.length ? (
        <View style={styles.section}>
          <Text style={styles.sectionTitle}>Also reported by</Text>
          {story.alsoReportedBy.map((r) => (
            <Pressable key={r.url} accessibilityRole="link" onPress={() => Linking.openURL(r.url)}>
              <Text style={styles.link}>{r.source}</Text>
            </Pressable>
          ))}
        </View>
      ) : null}

      <View style={styles.section}>
        <Pressable accessibilityRole="link" onPress={compare}>
          <Text style={styles.link}>Compare on Ground News</Text>
        </Pressable>
        {copied ? <Text style={styles.muted}>The article link is copied. Paste it in Ground News&apos;s search bar.</Text> : null}
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  container: { padding: 16, paddingTop: 56, gap: 10, backgroundColor: '#fff' },
  title: { fontSize: 24, fontWeight: '700' },
  muted: { color: '#666' },
  confirmed: { color: '#1b5e20' },
  body: { fontSize: 17, lineHeight: 25 },
  button: { backgroundColor: '#1a1a1a', borderRadius: 8, padding: 14, alignItems: 'center', marginTop: 8 },
  buttonText: { color: '#fff', fontSize: 16, fontWeight: '600' },
  section: { marginTop: 16, gap: 8 },
  sectionTitle: { fontSize: 16, fontWeight: '600' },
  link: { color: '#0a58ca', fontSize: 16 },
});
