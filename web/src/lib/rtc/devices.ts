// Firefox on Linux can list one camera id twice. Device lists are keyed by id,
// and either entry opens the same camera, so the first one stands for both.
export const uniqueDevices = (devices: MediaDeviceInfo[]) =>
  devices.filter(
    (device, index) => devices.findIndex((other) => other.deviceId === device.deviceId) === index
  );
