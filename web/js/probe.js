// The room's first resonance, asked of the core when the modal ceiling is below
// it and there is therefore no mode to show.
//
// The answer arrives later than the question and the room can change in between,
// so the value is filed under the room it was asked about. It is only ever read
// back for that room: a value for any other is absent, not approximately right.
//
// Only the dimensions identify a room here. They alone decide where the modes of
// a rigid box fall; the ceiling, the finishes and the openings do not move them.

const roomKey = (room) => `${room.lx}|${room.ly}|${room.lz}`;

/** @param analyze (payload, signal) => Promise of an /api/analyze response */
export function createFirstResonanceProbe(analyze) {
  let key = null;          // the room `hz` and the request belong to
  let hz = null;
  let controller = null;   // of the latest request

  /**
   * Say which room is current. A change drops the value and the request, and
   * returns true: whatever on the page quoted the old value is now wrong.
   */
  function retarget(room) {
    if (roomKey(room) === key) return false;
    if (controller) controller.abort();
    controller = null;
    key = roomKey(room);
    hz = null;
    return true;
  }

  return {
    retarget,

    /** The first resonance of `room` in Hz, or null if it is not known. */
    valueFor(room) {
      return roomKey(room) === key ? hz : null;
    },

    /**
     * Send `payload`, cancelling any earlier probe. Resolves to true when this
     * request is still the latest one and it found a mode. A probe that fails or
     * finds nothing is not an error: the page leaves the shorter sentence up.
     */
    async probe(payload) {
      retarget(payload.room);
      if (controller) controller.abort();
      const mine = new AbortController();
      controller = mine;

      try {
        const res = await analyze(payload, mine.signal);
        // Aborting does not unsend an answer already on its way.
        if (mine.signal.aborted || !res.modes || !res.modes.length) return false;
        hz = res.modes[0].freqHz;
        return true;
      } catch {
        return false;
      }
    },
  };
}
