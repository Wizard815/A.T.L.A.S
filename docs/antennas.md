# Antennas

Each radio needs an antenna made for its band, so one antenna can't serve
everything. But each band can have one swap point and three antennas.

| Radio | Band | Antennas |
| --- | --- | --- |
| Meshtastic | 915 MHz | the main swap system below |
| Wi-Fi (truck network, finding home) and Bluetooth | 2.4 GHz | one antenna per radio, on the back window; a 2.4 GHz omni on the camp mast for Truck Share range |
| LTE (modem HAT) and GPS | 700 to 2700 MHz, 1575 MHz | one 2-in-1 or 3-in-1 roof antenna: two LTE leads (MIMO) and a GNSS lead to the modem; not swapped. A cell booster would help phones and calls but gives Atlas no data, so the modem replaces it |
| Ham or GMRS radio (later) | 144 to 462 MHz | its own roof mount |

Weather is a sensor, not a radio, so it needs no antenna.

## The radio panel

One panel on the main unit's box with a labeled bulkhead socket per radio:
915 MHz (N-type), LTE main and diversity, GNSS, Wi-Fi (RP-SMA), Lil_Guy
(RP-SMA), and the radio receiver (SMA). Short pigtails inside, real cable
outside, so any antenna swaps at the panel without opening the box.

## Lil_Guy (XIAO ESP32C6)

Lil_Guy has its own small antenna on the board **and** a U.FL socket, with an
RF switch between them that its firmware flips. So it has both without a
splitter:

- **Cab (default):** the board antenna, for DASH, the mods and Zigbee sensors
  inside the truck. Mount the box so that side faces plastic, not metal.
- **Outside:** a short U.FL to RP-SMA pigtail to a socket on the box, then a
  2.4 GHz antenna (3 to 5 dBi) at the rear window or camp mast. Low-loss cable
  (LMR-200 or LMR-240) for anything over about 1 m. The dashboard's switch
  picks it.

Not on the roof: the metal roof sits between a roof antenna and everything in
the cab and bed.

Don't split one radio to two antennas: each side loses about half the power
and they interfere. And bands can't share: Meshtastic (915 MHz), Wi-Fi and
Lil_Guy (2.4 GHz) and LTE each need their own antenna. For one roof puck, buy a
multi-lead antenna (2x LTE, GNSS, Wi-Fi, and a 915 MHz lead if you find one):
one puck, a separate cable per radio.

## One swap point, three antennas (915 MHz)

- **Roof:** an NMO mount on the roof (waterproof, the standard truck mount), its
  cable running to a bulkhead N-type socket at the box.
- **Daily:** a short 3 dBi whip on the NMO mount.
- **Overlanding while driving:** a taller 5.8 to 8 dBi fiberglass antenna on the
  same NMO mount; it unscrews in seconds.
- **Camp:** unplug the roof cable at the bulkhead and plug in a 10 m LMR-400
  cable (about 1.3 dB lost at 915 MHz) to an antenna on a telescoping mast or
  hoisted up a tree. The 2.4 GHz camp antenna rides the same mast with its own
  cable.

Waterproofing: N-type connectors outside, self-amalgamating tape over every
outdoor joint, and a drip loop where cables enter.

## Longer range: a bigger Meshtastic radio

Height beats power: the antenna 10 m up a tree or mast gains more than any
amplifier. After that:

- **Station G2** (B&Q Consulting) in place of the RAK4631: built for
  Meshtastic, up to 30 dBm (1 W), a receive amplifier, runs from 12 V. US 915 MHz
  allows 1 W into an antenna of up to 6 dBi, so G2 + a 6 dBi antenna is the
  legal top. Set the G2's power down when using the 8 dBi whip.
- **A repeater left behind:** a small solar Meshtastic node (router role) high
  on a ridge or tree near camp.

Power limit: a RAK4631 sends at most about 22 dBm, so even an 8 dBi antenna stays
well under the US 915 MHz limit of 36 dBm EIRP.
