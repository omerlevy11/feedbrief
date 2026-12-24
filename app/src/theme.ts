import type { ComponentProps } from 'react';
import type Ionicons from '@expo/vector-icons/Ionicons';

// One dark look for the whole app: deep slate surfaces, a serif for
// headlines and a plain sans for everything else.
export const colors = {
  bg: '#121922',
  surface: '#1A2330',
  raised: '#243041',
  line: '#2A3647',
  text: '#E8ECF1',
  muted: '#8E9BAD',
  accent: '#5EB0EF',
  onAccent: '#0B1622',
  confirmed: '#4CC38A',
  error: '#F2828A',
};

export const fonts = {
  headline: 'Newsreader_600SemiBold',
  headlineBold: 'Newsreader_700Bold',
  body: 'PublicSans_400Regular',
  medium: 'PublicSans_500Medium',
  bold: 'PublicSans_600SemiBold',
};

type IconName = ComponentProps<typeof Ionicons>['name'];
type Look = { color: string; icon: IconName };

const looks: Record<string, Look> = {
  world: { color: '#E0A458', icon: 'earth' },
  tech: { color: '#8B9CF6', icon: 'hardware-chip-outline' },
  science: { color: '#5FC8C0', icon: 'flask-outline' },
  business: { color: '#7FCB7A', icon: 'trending-up' },
  politics: { color: '#E68A8A', icon: 'business-outline' },
  sport: { color: '#F0C75E', icon: 'football-outline' },
  health: { color: '#E58FC5', icon: 'medkit-outline' },
  entertainment: { color: '#C59BF0', icon: 'film-outline' },
  israel: { color: '#4FB3D9', icon: 'flag-outline' },
  cybersecurity: { color: '#F08A5D', icon: 'shield-half-outline' },
  travel: { color: '#B5D86A', icon: 'airplane-outline' },
};

const otherLook: Look = { color: '#9AA6B8', icon: 'newspaper-outline' };

// topicLook is the color and icon shown for a topic.
export function topicLook(name: string | null): Look {
  return (name && looks[name.toLowerCase()]) || otherLook;
}
