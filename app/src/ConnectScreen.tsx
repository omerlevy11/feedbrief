import Ionicons from '@expo/vector-icons/Ionicons';
import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { ApiError } from './api';
import { errorMessage } from './messages';
import { colors, fonts } from './theme';
import { parseServerUrl, type Settings } from './settings';

type Props = {
  // check tries the address and token against the server and throws an
  // ApiError if they don't work.
  check: (serverUrl: string, token: string) => Promise<void>;
  onConnected: (s: Settings) => void;
};

export function ConnectScreen({ check, onConnected }: Props) {
  const [address, setAddress] = useState('');
  const [token, setToken] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function connect() {
    const serverUrl = parseServerUrl(address);
    const t = token.trim();
    if (!serverUrl) {
      setError('Enter the server\'s https address, for example feedbrief.onrender.com.');
      return;
    }
    if (!t) {
      setError('Enter the token.');
      return;
    }
    setError(null);
    setBusy(true);
    try {
      await check(serverUrl, t);
    } catch (e) {
      // A server that just woke up answers 503 until its first fetch is
      // done; the address and token are still right.
      if (!(e instanceof ApiError && e.kind === 'not_ready')) {
        setError(errorMessage(e));
        setBusy(false);
        return;
      }
    }
    setBusy(false);
    onConnected({ serverUrl, token: t });
  }

  return (
    <View style={styles.container}>
      <View style={styles.brand}>
        <View style={styles.mark}>
          <Ionicons name="newspaper" size={30} color={colors.onAccent} />
        </View>
        <Text style={styles.wordmark}>feedbrief</Text>
        <Text style={styles.tagline}>Today&apos;s headlines from outlets you trust.</Text>
      </View>
      <Text style={styles.title}>Connect to your server</Text>
      <View style={styles.field}>
        <Ionicons name="globe-outline" size={18} color={colors.muted} />
        <TextInput
          accessibilityLabel="Server address"
          placeholder="feedbrief.onrender.com"
          placeholderTextColor={colors.muted}
          autoCapitalize="none"
          autoCorrect={false}
          keyboardType="url"
          value={address}
          onChangeText={setAddress}
          style={styles.input}
        />
      </View>
      <View style={styles.field}>
        <Ionicons name="key-outline" size={18} color={colors.muted} />
        <TextInput
          accessibilityLabel="Token"
          placeholder="Token"
          placeholderTextColor={colors.muted}
          autoCapitalize="none"
          autoCorrect={false}
          secureTextEntry
          value={token}
          onChangeText={setToken}
          style={styles.input}
        />
      </View>
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Pressable accessibilityRole="button" onPress={connect} disabled={busy} style={({ pressed }) => [styles.button, pressed && styles.pressed]}>
        {busy ? <ActivityIndicator color={colors.onAccent} /> : <Text style={styles.buttonText}>Connect</Text>}
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, justifyContent: 'center', padding: 24, gap: 12, backgroundColor: colors.bg },
  brand: { alignItems: 'center', gap: 8, marginBottom: 32 },
  mark: { width: 64, height: 64, borderRadius: 18, backgroundColor: colors.accent, alignItems: 'center', justifyContent: 'center' },
  wordmark: { color: colors.text, fontFamily: fonts.headlineBold, fontSize: 38, lineHeight: 44, marginTop: 6 },
  tagline: { color: colors.muted, fontFamily: fonts.body, fontSize: 15 },
  title: { color: colors.text, fontFamily: fonts.bold, fontSize: 18, marginBottom: 4 },
  field: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: 10,
    backgroundColor: colors.surface,
    borderWidth: 1,
    borderColor: colors.line,
    borderRadius: 14,
    paddingHorizontal: 14,
  },
  input: { flex: 1, color: colors.text, fontFamily: fonts.body, fontSize: 16, paddingVertical: 14 },
  error: { color: colors.error, fontFamily: fonts.body, fontSize: 14, lineHeight: 20 },
  button: { backgroundColor: colors.accent, borderRadius: 14, paddingVertical: 15, alignItems: 'center', marginTop: 4 },
  buttonText: { color: colors.onAccent, fontFamily: fonts.bold, fontSize: 16 },
  pressed: { opacity: 0.8 },
});
