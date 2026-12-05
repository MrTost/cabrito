export interface LiveStreamDevice {
  deviceId: string;
  deviceName: string;
  /** Category ids whose channels appear in this device's playlist without an
   * explicit channel assignment — e.g. the ephemeral ppv live events. */
  autoIncludeCategories?: string[];
}