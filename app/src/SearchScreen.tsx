import Ionicons from '@expo/vector-icons/Ionicons';
import { useEffect, useState } from 'react';
import { ActivityIndicator, FlatList, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import type { Client, Story } from './api';
import { errorMessage } from './messages';
import { searchStories } from './search';
import { colors, fonts, topicLook } from './theme';
import { timeAgo } from './timeAgo';
import { topicLabel } from './topicName';

type Props = {
  client: Client;
  onOpenStory: (story: Story) => void;
  onBack: () => void;
};

// SearchScreen searches today's stories from every topic, whatever topics
// Today shows.
export function SearchScreen({ client, onOpenStory, onBack }: Props) {
  const [stories, setStories] = useState<Story[] | null>(null);
  const [error, setError] = useState<unknown>(null);
  const [query, setQuery] = useState('');

  useEffect(() => {
    let current = true;
    client.getDigest([]).then(
      (d) => current && setStories(d.stories),
      (e: unknown) => current && setError(e),
    );
    return () => {
      current = false;
    };
  }, [client]);

  const results = stories ? searchStories(stories, query) : [];

  let empty;
  if (!stories) {
    empty = error ? (
      <Text style={styles.note}>{errorMessage(error)}</Text>
    ) : (
      <ActivityIndicator style={styles.spinner} color={colors.accent} />
    );
  } else if (!query.trim()) {
    empty = <Text style={styles.note}>Search {stories.length} stories from every topic.</Text>;
  } else {
    empty = <Text style={styles.note}>No stories match &quot;{query.trim()}&quot;.</Text>;
  }

  return (
    <View style={styles.screen}>
      <View style={styles.bar}>
        <Pressable accessibilityRole="button" accessibilityLabel="Back" onPress={onBack} hitSlop={8} style={styles.back}>
          <Ionicons name="chevron-back" size={22} color={colors.text} />
        </Pressable>
        <View style={styles.field}>
          <Ionicons name="search" size={18} color={colors.muted} />
          <TextInput
            accessibilityLabel="Search stories"
            placeholder="Search stories"
            placeholderTextColor={colors.muted}
            autoFocus
            autoCorrect={false}
            returnKeyType="search"
            clearButtonMode="while-editing"
            value={query}
            onChangeText={setQuery}
            style={styles.input}
          />
        </View>
      </View>
      <FlatList
        data={results}
        keyExtractor={(s) => s.id}
        keyboardShouldPersistTaps="handled"
        keyboardDismissMode="on-drag"
        contentContainerStyle={styles.content}
        ListEmptyComponent={empty}
        renderItem={({ item }) => <Result story={item} onPress={() => onOpenStory(item)} />}
      />
    </View>
  );
}

function Result({ story, onPress }: { story: Story; onPress: () => void }) {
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
  bar: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 16, paddingTop: 60, paddingBottom: 10 },
  back: { width: 40, height: 40, borderRadius: 20, backgroundColor: colors.raised, alignItems: 'center', justifyContent: 'center' },
  field: {
    flex: 1,
    flexDirection: 'row',
    alignItems: 'center',
    gap: 8,
    backgroundColor: colors.surface,
    borderRadius: 12,
    paddingHorizontal: 12,
  },
  input: { flex: 1, color: colors.text, fontFamily: fonts.body, fontSize: 16, paddingVertical: 12 },
  content: { paddingBottom: 40 },
  spinner: { marginTop: 40 },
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
