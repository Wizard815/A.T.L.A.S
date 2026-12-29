# Parts

Current plan (AGM battery, XIAO bridge). Wiring: [power.md](power.md) and
[system-map.md](system-map.md). Prices are rounded US guesses and not checked,
except the solar rows (checked 2026-12). Price a real cart before buying.

## Needed to run in the truck

| Part | For | Cost (USD) |
| --- | --- | --- |
| Raspberry Pi 3B+ and a microSD card | brain | owned |
| Geekworm X850 V3.0 (1 mSATA) or X852 (2), 64 GB mSATA | NAS, boot disk | board only (SSDs owned) |
| Seeed XIAO ESP32C6 | Lil_Guy, the bridge (an owned C3 SuperMini can stand in) | 5 to 7 |
| DS3231 clock module | keeps time with power off | 3 |
| Proto HAT | carrier board | 10 |
| 12 V 7 Ah AGM (PS-1270 size, 151 x 65 x 94 mm) | The_Juice | 20 to 30 |
| Dual-input ideal-diode board, 9 to 18 V or wider | truck or overland feeds the charger | 10 to 15 |
| Relay on ACC | switches the truck feed | 5 |
| CC/CV buck-boost, always enabled | 13.8 V, 1 A | 20 |
| Low-voltage cut-off: solid-state module under 5 mA, or the [LM393 circuit](power.md#budget-low-voltage-cut-off-optional-not-tested) | protects the battery | 1 to 15 |
| Pololu D24V50F5 (5 V 5 A, with EN), or a [Mini560 Pro](power.md#budget-buck-mini560-pro-fixed-5-v-with-en) | Pi power | 33, or a few |
| 10 k, 3.3 k, 1 k resistors, 2 Schottky diodes | EN pin | 1 |
| Pololu D36V6F5 | Lil_Guy power | 8 to 10 |
| Fuses (15 A, 7.5 A, 3 A, 1 on ACC, 1 on overland), 14 AWG wire, 2 diodes, PC817 + resistors | wiring, ignition sense | 30 |
| Aluminium box, cable glands | install | 60 |

## Solar

See [power.md](power.md#solar-on-the_juice).

| Part | For | Cost (USD) |
| --- | --- | --- |
| 10 W 12 V panel, Voc 23 V or less | charges all day | 20 to 30 |
| Genasun GV-5-Pb-12V | solar controller | 75 to 85 |
| 5 A inline fuse, MC4 extension, cable gland, MBR1045 diode | wiring | 28 |
| INA226, R010 shunt, address 0x45 | solar watts | 5 |

## Add per feature

| Part | For | Cost (USD) |
| --- | --- | --- |
| MeatPi WiCAN, or MCP2515 + 3.3 V SN65HVD230 board | OBD2 | 10 to 70 |
| Quectel EC25-AF + mPCIe-to-USB adapter with SIM slot + 2 pigtails | LTE and GPS | 65 |
| 2x2 LTE + GNSS roof antenna | LTE and GPS | 40 to 80 |
| Dedicated hotspot line, 15 GB | data | 10 a month |
| USB Wi-Fi adapter with antenna | finds home | 15 to 25 |
| 2 x INA226, R010 shunt (0x40 reserve, 0x41 overland) | battery readings | 10 |
| Anderson SB50 or Powerpole socket + fuse | overland battery input | 15 |
| Spare GM fob (programmed), 3 PC817, resistors, diode, plastic box | remote start | 55 to 160 |
| RAK4631 + 915 MHz antenna | Meshtastic | 60 to 90 |
| IMU: ISM330DHCX or LSM6DSV16BX (needs a driver) | tilt | 20 to 25 |
| BME280 (pressure, temperature, humidity); an SHT40 covers the last two | weather | 11 to 20 |
| DS18B20 probe + 4.7 kΩ | outside temperature | 5 |
