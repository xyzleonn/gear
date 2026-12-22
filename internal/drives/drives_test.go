package drives

import "testing"

const sample = `{"blockdevices":[
{"name":"sda","path":"/dev/sda","type":"disk","tran":"sata","rm":false,"size":480,"mountpoints":[],"children":[{"name":"sda3","path":"/dev/sda3","type":"part","size":4,"fstype":"ntfs","mountpoints":["/run/media/x/Windows"]}]},
{"name":"sdb","path":"/dev/sdb","type":"disk","tran":"usb","rm":true,"size":0,"model":"Speed Line","vendor":"Intenso ","mountpoints":[]},
{"name":"sdc","path":"/dev/sdc","type":"disk","tran":"usb","rm":false,"size":64000000000,"model":null,"vendor":null,"mountpoints":[null],"children":[
 {"name":"sdc1","path":"/dev/sdc1","type":"part","size":100,"fstype":"exfat","label":"FOTOS","mountpoints":["/run/media/x/FOTOS"],"fsused":40},
 {"name":"sdc2","path":"/dev/sdc2","type":"part","size":100,"fstype":"crypto_LUKS","mountpoints":[null],"children":[{"name":"luks","path":"/dev/mapper/luks","type":"crypt","size":90,"fstype":"ext4","label":"geheim","mountpoints":["/run/media/x/geheim"]}]}]},
{"name":"sdd","path":"/dev/sdd","type":"disk","tran":"usb","rm":false,"size":9,"mountpoints":[],"children":[{"name":"sdd1","path":"/dev/sdd1","type":"part","size":9,"fstype":"ext4","mountpoints":["/"]}]},
{"name":"mmcblk0","path":"/dev/mmcblk0","type":"disk","tran":"mmc","rm":false,"size":32,"fstype":"vfat","mountpoints":[]},
{"name":"sr0","path":"/dev/sr0","type":"rom","tran":"usb","rm":true,"size":1,"mountpoints":[]},
{"name":"nvme0n1","path":"/dev/nvme0n1","type":"disk","tran":"nvme","rm":false,"size":1,"mountpoints":["/"]}]}`

func TestOnlyRemovableDrivesAreListed(t *testing.T) {
	d, err := parse([]byte(sample))
	if err != nil || len(d) != 3 {
		t.Fatal(err, d)
	}
	if d[0].Name != "Intenso Speed Line" || d[0].Size != 0 || len(d[0].Volumes) != 0 {
		t.Error(d[0])
	}
	v := d[1].Volumes
	if d[1].Name != "Laufwerk" || len(v) != 2 || v[0].Label != "FOTOS" || v[0].Used != 40 || len(v[0].Mounts) != 1 {
		t.Fatal(d[1])
	}
	if !v[1].Encrypted || v[1].Opened != "/dev/mapper/luks" || v[1].Label != "geheim" || len(v[1].Mounts) != 1 {
		t.Error(v[1])
	}
	if !d[2].Card || d[2].Name != "Speicherkarte" || len(d[2].Volumes) != 1 {
		t.Error(d[2])
	}
}

func TestSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1500: "1,5 KB", 64_000_000_000: "64 GB", 999_900_000: "1,0 GB", 2_000_000_000_000: "2,0 TB"} {
		if got := Size(n); got != want {
			t.Errorf("%d: %s statt %s", n, got, want)
		}
	}
}
