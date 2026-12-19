import { expect, test } from 'vitest';
import { remoteEpisodes } from './wanted';
test('only distinct numbered episodes confirmed elsewhere and absent locally are offered', () => {
  const file = {
    server_id: 'shared',
    season: 2,
    episodes: [1, 2],
    numbering: 'season_episode',
    observation: 'observed',
  };
  const files = [
    file,
    file,
    { ...file, server_id: 'home', episodes: [1] },
    { ...file, observation: 'unconfirmed', episodes: [3] },
    { ...file, numbering: 'nfo', episodes: [0, 5] },
    { ...file, numbering: 'absolute', episodes: [4] },
  ];
  const servers = [
    { server_id: 'home', status: 'available' },
    { server_id: 'shared', status: 'available' },
  ];
  expect(remoteEpisodes(files, servers, 'home')).toEqual([
    { season: 2, episode: 2 },
    { season: 2, episode: 5 },
  ]);
  servers[1].status = 'uncertain';
  expect(remoteEpisodes(files, servers, 'home')).toEqual([]);
});
