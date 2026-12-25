import { useEffect, useRef, useState } from 'react';
import Ionicons from '@expo/vector-icons/Ionicons';
import { ActivityIndicator, Platform, Pressable, RefreshControl, SectionList, StyleSheet, Text, View } from 'react-native';

import { ApiError, type Client, type Digest, type Story } from './api';
import { newSince } from './history';
import { errorMessage } from './messages';
import { Picture } from './Picture';
import { PULL_TRIGGER } from './pull';
import { colors, fonts, topicLook } from './theme';
import { timeAgo } from './timeAgo';
import { topicLabel } from './topicName';
import { usePullToRefresh } from './usePullToRefresh';

type Props = {
  client: Client;
  onOpenStory: (story: Story) => void;
  onDisconnect: () => void;
  // The chosen topics; empty means all.
  topics: string[];
  onOpenTopics: () => void;
  onOpenSearch: () => void;
  onOpenSaved: () => void;
  marks?: Marks;
  // The last digest loaded for these topics, shown until the fetch returns.
  cached?: Digest | null;
  // Called with each digest the server returns, to keep it for next time.
  onLoaded?: (digest: Digest) => void;
};

type Section = { title: string; data: Story[] };

// Marks are what Today shows about earlier visits.
export type Marks = {
  // Ids shown on earlier visits, or null on the first visit.
  seenBefore: string[] | null;
  // Ids of stories already opened; shown dimmed.
  read: Set<string>;
  // Called with every story id once the digest loads.
  onShown: (ids: string[]) => void;
};

const OTHER = 'Other';

// How many stories a topic shows before its See all button.
export const TOPIC_PREVIEW = 5;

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

export function TodayScreen({
  client,
  onOpenStory,
  onDisconnect,
  topics,
  onOpenTopics,
  onOpenSearch,
  onOpenSaved,
  marks,
  cached,
  onLoaded,
}: Props) {
  // The last digest loaded shows at once; the fetch below replaces it.
  const [digest, setDigest] = useState<Digest | null>(cached ?? null);
  const [error, setError] = useState<unknown>(null);
  const [loading, setLoading] = useState(true);
  // Topics opened with See all.
  const [expanded, setExpanded] = useState<Set<string>>(new Set());

  // Bumped to fetch again (pull to refresh, Try again).
  const [attempt, setAttempt] = useState(0);

  // A ref, so a new marks object doesn't fetch again.
  const onShown = useRef(marks?.onShown);
  const loaded = useRef(onLoaded);
  useEffect(() => {
    onShown.current = marks?.onShown;
    loaded.current = onLoaded;
  });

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
          onShown.current?.(d.stories.map((s) => s.id));
          loaded.current?.(d);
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

  const listRef = useRef<SectionList<Story, Section & { total: number }>>(null);
  const pull = usePullToRefresh(() => listRef.current?.getScrollableNode(), load, digest !== null);

  if (!digest && loading) {
    return (
      <View style={styles.center}>
        <ActivityIndicator color={colors.accent} size="large" />
        <Text style={styles.centerText}>Getting the news. A sleeping server takes about a minute to wake.</Text>
      </View>
    );
  }

  if (!digest) {
    const badToken = error instanceof ApiError && error.kind === 'unauthorized';
    return (
      <View style={styles.center}>
        <Ionicons name="cloud-offline-outline" size={40} color={colors.muted} />
        <Text style={styles.errorText}>{errorMessage(error)}</Text>
        <Pressable accessibilityRole="button" onPress={load} style={styles.primary}>
          <Text style={styles.primaryText}>Try again</Text>
        </Pressable>
        {badToken ? (
          <Pressable accessibilityRole="button" onPress={onDisconnect} hitSlop={8}>
            <Text style={styles.link}>Disconnect</Text>
          </Pressable>
        ) : null}
      </View>
    );
  }

  // The top story leads on its own; its topic keeps its place in the order.
  const lead = digest.stories[0];
  const sections = groupByTopic(digest.stories)
    .map((sec) => ({ ...sec, data: sec.data.filter((s) => s !== lead) }))
    .filter((sec) => sec.data.length > 0)
    .map((sec) => ({ ...sec, total: sec.data.length, data: expanded.has(sec.title) ? sec.data : sec.data.slice(0, TOPIC_PREVIEW) }));
  const toggle = (title: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(title)) next.delete(title);
      else next.add(title);
      return next;
    });
  const read = marks?.read ?? new Set<string>();
  const fresh = newSince(marks?.seenBefore ?? null, digest.stories.map((s) => s.id));
  const isNew = (s: Story) => fresh.has(s.id) && !read.has(s.id);
  const newCount = digest.stories.filter(isNew).length;
  const updated = new Date(digest.updatedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' });

  // The website has no RefreshControl, so it shows its own indicator.
  const webIndicator = Platform.OS === 'web' && (pull > 0 || loading);

  return (
    <View style={styles.list}>
      {webIndicator ? (
        <View testID="pull-indicator" style={[styles.pull, { height: loading ? 56 : pull }]}>
          {loading ? (
            <ActivityIndicator color={colors.accent} />
          ) : (
            <Ionicons name={pull >= PULL_TRIGGER ? 'refresh' : 'arrow-down'} size={22} color={colors.accent} />
          )}
        </View>
      ) : null}
      <SectionList
        ref={listRef}
        style={styles.list}
        contentContainerStyle={styles.content}
        sections={sections}
        keyExtractor={(s) => s.id}
        refreshControl={<RefreshControl refreshing={loading} onRefresh={load} tintColor={colors.accent} colors={[colors.accent]} />}
        ListHeaderComponent={
          <View>
            <View style={styles.header}>
              <View style={styles.headerText}>
                <Text style={styles.date}>{new Date().toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' })}</Text>
                <Text style={styles.title}>Today</Text>
              </View>
              <View style={styles.headerButtons}>
                <Pressable accessibilityRole="button" accessibilityLabel="Search" onPress={onOpenSearch} hitSlop={8} style={styles.searchButton}>
                  <Ionicons name="search" size={18} color={colors.text} />
                </Pressable>
                <Pressable accessibilityRole="button" accessibilityLabel="Saved" onPress={onOpenSaved} hitSlop={8} style={styles.searchButton}>
                  <Ionicons name="bookmark-outline" size={18} color={colors.text} />
                </Pressable>
                <Pressable accessibilityRole="button" accessibilityLabel="Topics" onPress={onOpenTopics} hitSlop={8} style={styles.topicsButton}>
                  <Ionicons name="options-outline" size={18} color={colors.text} />
                  <Text style={styles.topicsText}>Topics</Text>
                </Pressable>
              </View>
            </View>
            <View style={styles.status}>
              <Ionicons name="time-outline" size={14} color={colors.muted} />
              <Text style={styles.statusText}>
                Updated {updated}
                {loading ? '. Checking for new stories…' : ''}
              </Text>
            </View>
            {newCount ? (
              <View style={styles.status}>
                <Ionicons name="sparkles-outline" size={14} color={colors.accent} />
                <Text style={[styles.statusText, styles.newText]}>{newCount} new since your last visit</Text>
              </View>
            ) : null}
            {error ? <Text style={styles.banner}>{errorMessage(error)}</Text> : null}
            {digest.failedFeeds.length ? (
              <View style={styles.status}>
                <Ionicons name="alert-circle-outline" size={14} color={colors.muted} />
                <Text style={styles.statusText}>Couldn&apos;t fetch: {digest.failedFeeds.join(', ')}</Text>
              </View>
            ) : null}
            {lead ? <LeadStory story={lead} isNew={isNew(lead)} read={read.has(lead.id)} onPress={() => onOpenStory(lead)} /> : null}
          </View>
        }
        renderSectionHeader={({ section }) => {
          const look = topicLook(section.data[0]?.category ?? null);
          return (
            <View style={styles.sectionHeader}>
              <View style={[styles.sectionIcon, { backgroundColor: look.color + '26' }]}>
                <Ionicons name={look.icon} size={16} color={look.color} />
              </View>
              <Text accessibilityRole="header" style={styles.sectionTitle}>
                {section.title}
              </Text>
            </View>
          );
        }}
        renderItem={({ item, index, section }) => (
          <StoryRow
            story={item}
            last={index === section.data.length - 1}
            isNew={isNew(item)}
            read={read.has(item.id)}
            onPress={() => onOpenStory(item)}
          />
        )}
        ListEmptyComponent={lead ? undefined : <Text style={styles.empty}>No stories right now. Pull down to check again.</Text>}
        renderSectionFooter={({ section }) =>
          section.total > TOPIC_PREVIEW ? (
            <SeeAll title={section.title} total={section.total} open={expanded.has(section.title)} onPress={() => toggle(section.title)} />
          ) : null
        }
        stickySectionHeadersEnabled={false}
      />
    </View>
  );
}

function SeeAll({ title, total, open, onPress }: { title: string; total: number; open: boolean; onPress: () => void }) {
  const label = open ? `Show fewer ${title} stories` : `See all ${total} ${title} stories`;
  return (
    <Pressable accessibilityRole="button" accessibilityLabel={label} onPress={onPress} hitSlop={6} style={({ pressed }) => [styles.seeAll, pressed && styles.pressed]}>
      <Text style={styles.seeAllText}>{open ? 'Show fewer' : `See all ${total}`}</Text>
      <Ionicons name={open ? 'chevron-up' : 'chevron-down'} size={16} color={colors.accent} />
    </Pressable>
  );
}

function Meta({ story, isNew }: { story: Story; isNew: boolean }) {
  const ago = timeAgo(story.publishedAt);
  return (
    <View style={styles.meta}>
      {isNew ? <Text style={styles.newBadge}>New</Text> : null}
      <Text style={styles.source}>{story.source}</Text>
      {ago ? <Text style={styles.ago}>{ago}</Text> : null}
    </View>
  );
}

export function Confirmed({ count }: { count: number }) {
  if (count < 2) return null;
  return (
    <View style={styles.confirmed}>
      <Ionicons name="checkmark-circle" size={14} color={colors.confirmed} />
      <Text style={styles.confirmedText}>Confirmed by {count} outlets</Text>
    </View>
  );
}

type ItemProps = { story: Story; isNew: boolean; read: boolean; onPress: () => void };

function LeadStory({ story, isNew, read, onPress }: ItemProps) {
  const look = topicLook(story.category);
  return (
    <Pressable testID={`lead-${story.id}`} onPress={onPress} style={({ pressed }) => [styles.lead, read && styles.read, pressed && styles.pressed]}>
      {story.imageUrl ? (
        <Picture testID="lead-picture" uri={story.imageUrl} style={styles.leadImage} />
      ) : (
        <View style={[styles.leadImage, styles.leadPlaceholder, { backgroundColor: look.color + '1F' }]}>
          <Ionicons name={look.icon} size={56} color={look.color} />
        </View>
      )}
      <View style={styles.leadBody}>
        {story.category ? (
          <View style={styles.chip}>
            <Ionicons name={look.icon} size={12} color={look.color} />
            <Text style={[styles.chipText, { color: look.color }]}>{topicLabel(story.category)}</Text>
          </View>
        ) : null}
        <Text style={styles.leadTitle}>{story.title}</Text>
        {story.summary ? (
          <Text style={styles.leadSummary} numberOfLines={3}>
            {story.summary}
          </Text>
        ) : null}
        <Meta story={story} isNew={isNew} />
        <Confirmed count={story.confirmedBy} />
      </View>
    </Pressable>
  );
}

function StoryRow({ story, last, isNew, read, onPress }: ItemProps & { last: boolean }) {
  return (
    <Pressable
      testID={`row-${story.id}`}
      onPress={onPress}
      style={({ pressed }) => [styles.row, !last && styles.rowDivider, read && styles.read, pressed && styles.pressed]}
    >
      <View style={styles.rowText}>
        <Text style={styles.headline}>{story.title}</Text>
        <Meta story={story} isNew={isNew} />
        <Confirmed count={story.confirmedBy} />
      </View>
      {story.imageUrl ? (
        <Picture testID={`picture-${story.id}`} uri={story.imageUrl} style={styles.thumb} />
      ) : null}
    </Pressable>
  );
}

const styles = StyleSheet.create({
  list: { flex: 1, backgroundColor: colors.bg },
  content: { paddingBottom: 40 },
  center: { flex: 1, alignItems: 'center', justifyContent: 'center', padding: 32, gap: 16, backgroundColor: colors.bg },
  centerText: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, textAlign: 'center', lineHeight: 22 },
  errorText: { color: colors.text, fontFamily: fonts.body, fontSize: 16, textAlign: 'center', lineHeight: 23 },
  primary: { backgroundColor: colors.accent, borderRadius: 12, paddingVertical: 12, paddingHorizontal: 28 },
  primaryText: { color: colors.onAccent, fontFamily: fonts.bold, fontSize: 16 },
  link: { color: colors.accent, fontFamily: fonts.medium, fontSize: 16 },
  header: { flexDirection: 'row', alignItems: 'flex-end', justifyContent: 'space-between', paddingHorizontal: 20, paddingTop: 60 },
  headerText: { gap: 2 },
  date: { color: colors.muted, fontFamily: fonts.medium, fontSize: 14 },
  title: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 40, lineHeight: 46 },
  headerButtons: { flexDirection: 'row', alignItems: 'center', gap: 8, marginBottom: 6 },
  searchButton: { width: 38, height: 38, borderRadius: 19, backgroundColor: colors.raised, alignItems: 'center', justifyContent: 'center' },
  topicsButton: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 6,
    backgroundColor: colors.raised,
    borderRadius: 20,
    paddingVertical: 8,
    paddingHorizontal: 14,
  },
  topicsText: { color: colors.text, fontFamily: fonts.medium, fontSize: 14 },
  status: { flexDirection: 'row', alignItems: 'center', gap: 6, paddingHorizontal: 20, paddingTop: 6 },
  statusText: { color: colors.muted, fontFamily: fonts.body, fontSize: 13, flexShrink: 1 },
  banner: { color: colors.error, fontFamily: fonts.body, fontSize: 14, paddingHorizontal: 20, paddingTop: 8 },
  lead: { marginHorizontal: 16, marginTop: 20, borderRadius: 18, backgroundColor: colors.surface, overflow: 'hidden' },
  leadImage: { width: '100%', aspectRatio: 16 / 9, backgroundColor: colors.raised },
  leadPlaceholder: { alignItems: 'center', justifyContent: 'center' },
  leadBody: { padding: 18, gap: 10 },
  leadTitle: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 26, lineHeight: 32 },
  leadSummary: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, lineHeight: 22 },
  chip: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  chipText: { fontFamily: fonts.bold, fontSize: 13 },
  sectionHeader: { flexDirection: 'row', alignItems: 'center', gap: 10, paddingHorizontal: 20, paddingTop: 28, paddingBottom: 6 },
  sectionIcon: { width: 28, height: 28, borderRadius: 8, alignItems: 'center', justifyContent: 'center' },
  sectionTitle: { color: colors.text, fontFamily: fonts.bold, fontSize: 19 },
  row: { flexDirection: 'row', gap: 14, marginHorizontal: 20, paddingVertical: 14, alignItems: 'flex-start' },
  rowDivider: { borderBottomWidth: StyleSheet.hairlineWidth, borderBottomColor: colors.line },
  rowText: { flex: 1, gap: 6 },
  headline: { color: colors.text, fontFamily: fonts.headline, fontSize: 18, lineHeight: 24 },
  thumb: { width: 88, height: 88, borderRadius: 12, backgroundColor: colors.raised },
  meta: { flexDirection: 'row', alignItems: 'center', gap: 10, flexWrap: 'wrap' },
  source: { color: colors.text, opacity: 0.8, fontFamily: fonts.medium, fontSize: 13 },
  ago: { color: colors.muted, fontFamily: fonts.body, fontSize: 13 },
  confirmed: { flexDirection: 'row', alignItems: 'center', gap: 5 },
  confirmedText: { color: colors.confirmed, fontFamily: fonts.medium, fontSize: 13 },
  pull: { alignItems: 'center', justifyContent: 'center', overflow: 'hidden' },
  seeAll: { flexDirection: 'row', alignItems: 'center', gap: 4, marginHorizontal: 20, paddingVertical: 12 },
  seeAllText: { color: colors.accent, fontFamily: fonts.medium, fontSize: 15 },
  newText: { color: colors.accent },
  newBadge: { color: colors.accent, fontFamily: fonts.bold, fontSize: 13 },
  // Read stories stay in place, quieter.
  read: { opacity: 0.55 },
  pressed: { opacity: 0.7 },
  empty: { color: colors.muted, fontFamily: fonts.body, fontSize: 15, padding: 20 },
});
