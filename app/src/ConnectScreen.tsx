import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, Text, TextInput, View } from 'react-native';

import { ApiError } from './api';
import { errorMessage } from './messages';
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
      <Text style={styles.title}>Connect to your server</Text>
      <TextInput
        accessibilityLabel="Server address"
        placeholder="feedbrief.onrender.com"
        placeholderTextColor="#999"
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        value={address}
        onChangeText={setAddress}
        style={styles.input}
      />
      <TextInput
        accessibilityLabel="Token"
        placeholder="Token"
        placeholderTextColor="#999"
        autoCapitalize="none"
        autoCorrect={false}
        secureTextEntry
        value={token}
        onChangeText={setToken}
        style={styles.input}
      />
      {error ? <Text style={styles.error}>{error}</Text> : null}
      <Pressable accessibilityRole="button" onPress={connect} disabled={busy} style={styles.button}>
        {busy ? <ActivityIndicator color="#fff" /> : <Text style={styles.buttonText}>Connect</Text>}
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, justifyContent: 'center', padding: 24, gap: 12, backgroundColor: '#fff' },
  title: { fontSize: 22, fontWeight: '600', marginBottom: 8 },
  input: { borderWidth: 1, borderColor: '#ccc', borderRadius: 8, padding: 12, fontSize: 16 },
  error: { color: '#b00020' },
  button: { backgroundColor: '#1a1a1a', borderRadius: 8, padding: 14, alignItems: 'center' },
  buttonText: { color: '#fff', fontSize: 16, fontWeight: '600' },
});
