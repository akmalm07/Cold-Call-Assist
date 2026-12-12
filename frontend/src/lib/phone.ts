import type { TelnyxRTC } from "@telnyx/webrtc";

type BrowserCall = ReturnType<TelnyxRTC["newCall"]>;

export async function connectPhone(
  input: { id: string; number: string; from: string; token: string },
  microphone: MediaStream,
  output: HTMLAudioElement,
  onEnd: () => void,
) {
  const { TelnyxRTC: Client } = await import("@telnyx/webrtc");
  const client = new Client({ login_token: input.token });
  let call: BrowserCall | undefined;
  let stopped = false;

  function stop() {
    if (stopped) return;
    stopped = true;
    call?.hangup();
    void client.disconnect();
    microphone.getTracks().forEach((track) => track.stop());
  }

  try {
    await new Promise<void>((resolve, reject) => {
      const timeout = window.setTimeout(() => fail(new Error("Telnyx did not connect to your browser.")), 12000);
      function fail(error: Error) {
        window.clearTimeout(timeout);
        reject(error);
      }
      client.on("telnyx.error", () => fail(new Error("Telnyx could not connect to your browser.")));
      client.on("telnyx.notification", (notification) => {
        const active = notification.call;
        if (notification.type !== "callUpdate" || !active || active.id !== call?.id) return;
        if (["hangup", "destroy", "purge"].includes(active.state) && !stopped) {
          stop();
          onEnd();
        }
      });
      client.on("telnyx.ready", () => {
        if (call || stopped) return;
        try {
          call = client.newCall({
            destinationNumber: input.number, callerNumber: input.from,
            audio: true, video: false, localStream: microphone, remoteElement: output,
            customHeaders: [{ name: "X-Call-Assist-ID", value: input.id }],
          });
          window.clearTimeout(timeout);
          resolve();
        } catch (error) {
          fail(error instanceof Error ? error : new Error("The browser could not place the call."));
        }
      });
      Promise.resolve(client.connect()).catch(fail);
    });
  } catch (error) {
    stop();
    throw error;
  }

  return {
    stop,
    mute(muted: boolean) {
      if (muted) call?.muteAudio();
      else call?.unmuteAudio();
    },
  };
}
