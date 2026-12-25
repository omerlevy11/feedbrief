import Ionicons from '@expo/vector-icons/Ionicons';
import { FlatList, Pressable, StyleSheet, Text, View } from 'react-native';

import type { Story } from './api';
import { colors, fonts, topicLook } from './theme';
import { timeAgo } from './timeAgo';
import { topicLabel } from './topicName';

type Props = {
  // Newest saved first.
  stories: Story[];
  onOpenStory: (story: Story) => void;
  onBack: () => void;
};

export function SavedScreen({ stories, onOpenStory, onBack }: Props) {
  return (
    <View style={styles.screen}>
      <View style={styles.bar}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={onBack} hitSlop={8} style={styles.back}>
          <Ionicons name="chevron-back" size={22} color={colors.text} />
        </Pressable>
        <Text accessibilityRole="header" style={styles.title}>
          Saved
        </Text>
      </View>
      <FlatList
        data={stories}
        keyExtractor={(s) => s.id}
        contentContainerStyle={styles.content}
        ListEmptyComponent={
          <Text style={styles.note}>Nothing saved yet. Tap the bookmark on a story to keep it here, even after it leaves Today.</Text>
        }
        renderItem={({ item }) => <Row story={item} onPress={() => onOpenStory(item)} />}
      />
    </View>
  );
}

function Row({ story, onPress }: { story: Story; onPress: () => void }) {
  const look = topicLook(story.category);
  const ago = timeAgo(story.publishedAt);
  return (
    <Pressable onPress={onPress} style={({ pressed }) => [styles.row, pressed && styles.pressed]}>
      {story.category ? (
        <View style={styles.chip}>
          <Ionicons name={look.icon} size={12} color={look.color} />
          <Text style={[styles.chipText, { color: look.color }]}>{topicLabel(story.category)}</Text>
        </View>
      ) : null}
      <Text style={styles.headline}>{story.title}</Text>
      <View style={styles.meta}>
        <Text style={styles.source}>{story.source}</Text>
        {ago ? <Text style={styles.ago}>{ago}</Text> : null}
      </View>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  screen: { flex: 1, backgroundColor: colors.bg },
  bar: { flexDirection: 'row', alignItems: 'center', gap: 14, paddingHorizontal: 16, paddingTop: 60, paddingBottom: 10 },
  back: { width: 40, height: 40, borderRadius: 20, backgroundColor: colors.raised, alignItems: 'center', justifyContent: 'center' },
  title: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 30, lineHeight: 36 },
  content: { paddingBottom: 40 },
  note: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, lineHeight: 22, padding: 20 },
  row: {
    gap: 6,
    marginHorizontal: 20,
    paddingVertical: 14,
    borderBottomWidth: StyleSheet.hairlineWidth,
    borderBottomColor: colors.line,
  },
  chip: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  chipText: { fontFamily: fonts.bold, fontSize: 13 },
  headline: { color: colors.text, fontFamily: fonts.headline, fontSize: 18, lineHeight: 24 },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 10, flexWrap: 'wrap' },
  source: { color: colors.text, opacity: 0.8, fontFamily: fonts.medium, fontSize: 13 },
  ago: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  pressed: { opacity: 0.7 },
});
