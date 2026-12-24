import { useState } from 'react';
import { Image, type ImageStyle, type StyleProp } from 'react-native';

// BBC feeds link a 240 px wide picture, which looks soft on a phone. The
// width is part of the address, so Picture asks for 976 px instead. BBC
// doesn't document which widths exist, so if the wider one fails to load,
// Picture falls back to the feed's own address.
const BBC_SMALL = /^(https:\/\/ichef\.bbci\.co\.uk\/ace\/standard\/)240\//;

// largerPicture is the address of a wider version of a feed picture, or the
// address itself when no wider one is known.
export function largerPicture(uri: string): string {
  return uri.replace(BBC_SMALL, '$1976/');
}

type Props = { uri: string; style: StyleProp<ImageStyle>; testID?: string };

// Picture shows a feed picture, as wide a version as it can get.
export function Picture({ uri, style, testID }: Props) {
  const [failed, setFailed] = useState(false);
  const wider = largerPicture(uri);
  return (
    <Image
      testID={testID}
      source={{ uri: failed ? uri : wider }}
      onError={() => setFailed(true)}
      style={style}
      resizeMode="cover"
    />
  );
}
