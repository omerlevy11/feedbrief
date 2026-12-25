import Ionicons from '@expo/vector-icons/Ionicons';
import * as Clipboard from 'expo-clipboard';
import { useState } from 'react';
import { Linking, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';

import type { Story } from './api';
import { Picture } from './Picture';
import { colors, fonts, topicLook } from './theme';
import { topicLabel } from './topicName';

// Ground News documents no link format for its search, only pasting an
// article link into the search bar (help.ground.news, "How to Search for
// Articles"). So the app copies the link and opens the site.
const GROUND_NEWS = 'https://ground.news/';

type Props = { story: Story; onBack: () => void; saved: boolean; onToggleSave: () => void };

export function StoryScreen({ story, onBack, saved, onToggleSave }: Props) {
  const [copied, setCopied] = useState(false);
  const look = topicLook(story.category);

  async function compare() {
    await Clipboard.setStringAsync(story.url);
    setCopied(true);
    await Linking.openURL(GROUND_NEWS);
  }

  const published = story.publishedAt
    ? new Date(story.publishedAt).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
    : null;

  return (
    <ScrollView style={styles.screen} contentContainerStyle={styles.content}>
      {story.imageUrl ? (
        <Picture testID="story-picture" uri={story.imageUrl} style={styles.picture} />
      ) : (
        <View style={styles.noPicture} />
      )}
      <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={onBack} hitSlop={8} style={[styles.overlay, styles.back]}>
        <Ionicons name="chevron-back" size={22} color={colors.text} />
      </Pressable>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={saved ? 'Remove from saved' : 'Save for later'}
        onPress={onToggleSave}
        hitSlop={8}
        style={[styles.overlay, styles.save]}
      >
        <Ionicons name={saved ? 'bookmark' : 'bookmark-outline'} size={20} color={saved ? colors.accent : colors.text} />
      </Pressable>

      <View style={styles.body}>
        {story.category ? (
          <View style={[styles.chip, { backgroundColor: look.color + '22' }]}>
            <Ionicons name={look.icon} size={13} color={look.color} />
            <Text style={[styles.chipText, { color: look.color }]}>{topicLabel(story.category)}</Text>
          </View>
        ) : null}
        <Text style={styles.title}>{story.title}</Text>
        <View style={styles.meta}>
          <Text style={styles.source}>{story.source}</Text>
          {published ? <Text style={styles.muted}>{published}</Text> : null}
        </View>

        {story.confirmedBy > 1 ? (
          <View style={styles.confirmed}>
            <Ionicons name="shield-checkmark" size={20} color={colors.confirmed} />
            <Text style={styles.confirmedText}>Confirmed by {story.confirmedBy} outlets</Text>
          </View>
        ) : null}

        {story.summary ? <Text style={styles.summary}>{story.summary}</Text> : null}

        <Pressable
          accessibilityRole="link"
          accessibilityLabel={`Read on ${story.source}`}
          onPress={() => Linking.openURL(story.url)}
          style={({ pressed }) => [styles.primary, pressed && styles.pressed]}
        >
          <Text style={styles.primaryText}>Read on {story.source}</Text>
          <Ionicons name="open-outline" size={18} color={colors.onAccent} />
        </Pressable>

        {story.alsoReportedBy.length ? (
          <View style={styles.card}>
            <Text style={styles.cardTitle}>Also reported by</Text>
            {story.alsoReportedBy.map((r, i) => (
              <Pressable
                key={r.url}
                accessibilityRole="link"
                accessibilityLabel={r.source}
                onPress={() => Linking.openURL(r.url)}
                style={({ pressed }) => [styles.outlet, i > 0 && styles.outletDivider, pressed && styles.pressed]}
              >
                <Ionicons name="newspaper-outline" size={18} color={colors.muted} />
                <Text style={styles.outletName}>{r.source}</Text>
                <Ionicons name="chevron-forward" size={18} color={colors.muted} />
              </Pressable>
            ))}
          </View>
        ) : null}

        <Pressable
          accessibilityRole="link"
          accessibilityLabel="Compare on Ground News"
          onPress={compare}
          style={({ pressed }) => [styles.card, styles.compare, pressed && styles.pressed]}
        >
          <View style={styles.compareIcon}>
            <Ionicons name="git-compare-outline" size={20} color={colors.accent} />
          </View>
          <View style={styles.compareText}>
            <Text style={styles.outletName}>Compare on Ground News</Text>
            <Text style={styles.muted}>
              {copied ? 'The article link is copied. Paste it in Ground News\u2019s search bar.' : 'See how other outlets cover it.'}
            </Text>
          </View>
        </Pressable>
      </View>
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.bg },
  content: { paddingBottom: 48 },
  picture: { width: '100%', aspectRatio: 16 / 10, backgroundColor: colors.raised },
  noPicture: { height: 104 },
  // The round buttons over the top of the picture.
  overlay: {
    position: 'absolute',
    top: 52,
    width: 40,
    height: 40,
    borderRadius: 20,
    backgroundColor: 'rgba(18, 25, 34, 0.8)',
    alignItems: 'center',
    justifyContent: 'center',
  },
  back: { left: 16 },
  save: { right: 16 },
  body: { padding: 20, gap: 14 },
  chip: { flexDirection: 'row', alignItems: 'center', alignSelf: 'flex-start', gap: 6, borderRadius: 14, paddingVertical: 5, paddingHorizontal: 10 },
  chipText: { fontFamily: fonts.bold, fontSize: 13 },
  title: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 30, lineHeight: 36 },
  meta: { flexDirection: 'row', flexWrap: 'wrap', gap: 10, alignItems: 'center' },
  source: { color: colors.text, fontFamily: fonts.bold, fontSize: 14 },
  muted: { color: colors.muted, fontFamily: fonts.body, fontSize: 14, lineHeight: 20 },
  confirmed: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: colors.confirmed + '1A',
    borderRadius: 12,
    padding: 12,
  },
  confirmedText: { color: colors.confirmed, fontFamily: fonts.bold, fontSize: 15 },
  summary: { color: colors.text, fontFamily: 'Newsreader_400Regular', fontSize: 19, lineHeight: 29 },
  primary: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    backgroundColor: colors.accent,
    borderRadius: 14,
    paddingVertical: 15,
    marginTop: 4,
  },
  primaryText: { color: colors.onAccent, fontFamily: fonts.bold, fontSize: 16 },
  card: { backgroundColor: colors.surface, borderRadius: 16, paddingHorizontal: 16, paddingVertical: 6 },
  cardTitle: { color: colors.muted, fontFamily: fonts.medium, fontSize: 14, paddingTop: 10, paddingBottom: 4 },
  outlet: { flexDirection: 'row', alignItems: 'center', gap: 12, paddingVertical: 13 },
  outletDivider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.line },
  outletName: { flex: 1, color: colors.text, fontFamily: fonts.medium, fontSize: 16 },
  compare: { flexDirection: 'row', alignItems: 'center', gap: 14, paddingVertical: 14 },
  compareIcon: { width: 40, height: 40, borderRadius: 12, backgroundColor: colors.accent + '1F', alignItems: 'center', justifyContent: 'center' },
  compareText: { flex: 1, gap: 2 },
  pressed: { opacity: 0.7 },
});
