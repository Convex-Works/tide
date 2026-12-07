import { expect, test, type Page } from '@playwright/test';
import { fakeSfu, fakeSfuLaunchArgs } from './fake-sfu';
import { defaultState, mockApi } from './mock-api';

// Does the in-room device menu survive two entries that share one deviceId?
// This is the shape Firefox reports on Linux (capture + metadata node of one
// camera), and the shape the pre-join fix dedupes.

test.use({ launchOptions: { args: fakeSfuLaunchArgs } });

interface FakeDevice {
  kind: MediaDeviceKind;
  deviceId: string;
  label: string;
}

async function installDevices(page: Page, devices: FakeDevice[]): Promise<void> {
  await page.addInitScript((initial) => {
    MediaDevices.prototype.enumerateDevices = async function () {
      return initial.map(
        (device) => ({ ...device, groupId: 'test', toJSON: () => ({}) }) as MediaDeviceInfo
      );
    };
    MediaDevices.prototype.getUserMedia = async function (constraints) {
      const stream = new MediaStream();
      for (const kind of ['video', 'audio'] as const) {
        const constraint = constraints?.[kind];
        if (!constraint) continue;
        const known = initial.filter((device) => device.kind === `${kind}input`);
        const deviceId = known[0]?.deviceId ?? '';
        let track: MediaStreamTrack;
        if (kind === 'video') {
          const canvas = document.createElement('canvas');
          canvas.width = 320;
          canvas.height = 240;
          canvas.getContext('2d')?.fillRect(0, 0, 320, 240);
          track = canvas.captureStream(15).getVideoTracks()[0];
        } else {
          const context = new AudioContext();
          const destination = context.createMediaStreamDestination();
          context.createOscillator().connect(destination);
          track = destination.stream.getAudioTracks()[0];
        }
        const settings = track.getSettings.bind(track);
        track.getSettings = () => ({ ...settings(), deviceId });
        stream.addTrack(track);
      }
      return stream;
    };
  }, devices);
}

async function setup(page: Page, devices: FakeDevice[]): Promise<void> {
  const state = defaultState();
  state.signedIn = false;
  state.rooms = [{ ...state.rooms[0], lobby_enabled: false }];
  await mockApi(page, state);
  await fakeSfu(page);
  await installDevices(page, devices);
}

test('the in-room device menu survives two entries with one device id', async ({ page }) => {
  await setup(page, [
    { kind: 'videoinput', deviceId: 'cam-dup', label: 'Integrated Camera: Integrated C' },
    { kind: 'videoinput', deviceId: 'cam-dup', label: 'Integrated Camera: Integrated I' },
    { kind: 'audioinput', deviceId: 'mic-a', label: 'Desk microphone' }
  ]);

  await page.goto('/m/standup');
  await page.getByRole('textbox', { name: 'Name' }).fill('Grace Guest');
  await page.getByRole('button', { name: 'Join meeting' }).click();
  await expect(page.getByRole('navigation', { name: 'Meeting controls' })).toBeVisible({
    timeout: 20_000
  });

  await page.getByRole('button', { name: 'Choose camera' }).click();
  await expect(page.getByRole('menuitemradio').first()).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Meeting controls' })).toBeVisible();
});
