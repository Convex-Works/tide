// One physical device can arrive more than once with the same id: Firefox on
// Linux lists the capture and metadata node of a camera under one deviceId,
// and before permission every device of a kind can carry an empty one. The
// UI keys device lists by id, so keep the first of each id and drop the rest.
export function uniqueDevices(devices: MediaDeviceInfo[]): MediaDeviceInfo[] {
  const seen = new Set<string>();
  return devices.filter((device) => {
    const key = device.deviceId || `${device.kind}:`;
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
}
