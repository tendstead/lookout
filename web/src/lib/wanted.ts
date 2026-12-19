import { confirmedNumbering, type FileItem } from './file-comparison';
import type { Availability } from './server-types';

export function remoteEpisodes(
  files: Pick<
    FileItem,
    'server_id' | 'numbering' | 'season' | 'episodes' | 'observation'
  >[],
  servers: Pick<Availability, 'server_id' | 'status'>[],
  myServer: string,
) {
  const episodes = new Map<string, { season: number; episode: number }>();
  const available = new Set(
    servers.filter((s) => s.status === 'available').map((s) => s.server_id),
  );
  const local = new Set<string>();
  for (const file of files) {
    if (
      !file.server_id ||
      !available.has(file.server_id) ||
      !confirmedNumbering(file) ||
      file.season == null ||
      !['observed', 'stable'].includes(file.observation)
    )
      continue;
    for (const episode of file.episodes ?? []) {
      if (episode < 1) continue;
      const key = file.season + ':' + episode;
      if (file.server_id === myServer) local.add(key);
      else episodes.set(key, { season: file.season, episode });
    }
  }
  for (const key of local) episodes.delete(key);
  return [...episodes.values()].sort(
    (a, b) => a.season - b.season || a.episode - b.episode,
  );
}
