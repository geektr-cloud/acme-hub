function encodeUserInfo(value: string) {
  return encodeURIComponent(value).replace(
    /[!'()*]/g,
    (character) => `%${character.charCodeAt(0).toString(16).toUpperCase()}`,
  );
}

export function formatAcmeHubDsn(
  consumerId: string,
  token: string,
  publicOrigin: string = __ACMEHUB_PUBLIC_ORIGIN__,
) {
  const host = new URL(publicOrigin).host;
  return `acmehub://${encodeUserInfo(consumerId)}:${encodeUserInfo(token)}@${host}`;
}
