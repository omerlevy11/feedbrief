// topicLabel is how a topic is shown: the server's name, capitalized.
export function topicLabel(name: string): string {
  return name.charAt(0).toUpperCase() + name.slice(1);
}
