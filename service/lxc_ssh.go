package service

import (
	"fmt"
	"time"
)

func waitProvisionCloudInit(name string) error {
	const script = `if command -v cloud-init >/dev/null 2>&1; then cloud-init status --wait; fi`
	_, err := lxcStorageCommand(3*time.Minute, "exec", name, "--", "sh", "-ec", script)
	return err
}

// OpenSSH uses the first value in global scope, including values read from Include files.
// Put the managed block before any Include or Match and leave image-provided files intact.
const provisionSSHScript = `set -eu
config=/etc/ssh/sshd_config
begin='# BEGIN LABPANEL ROOT SSH'
end='# END LABPANEL ROOT SSH'
sshd=$(command -v sshd || true)
[ -n "$sshd" ] || sshd=/usr/sbin/sshd
if [ ! -x "$sshd" ] || [ ! -f "$config" ]; then
    echo 'OpenSSH server (sshd) is not installed' >&2
    exit 1
fi

unit=ssh.service
if [ "$(systemctl show -p LoadState --value "$unit")" != loaded ]; then
    unit=sshd.service
    [ "$(systemctl show -p LoadState --value "$unit")" = loaded ]
fi

original=$(mktemp /etc/ssh/.labpanel-original.XXXXXX)
candidate=$(mktemp /etc/ssh/.labpanel-candidate.XXXXXX)
changed=0
cleanup() {
    result=$?
    if [ "$result" -ne 0 ] && [ "$changed" -eq 1 ]; then
        cp -p "$original" "$config"
        systemctl restart "$unit" || true
    fi
    rm -f "$candidate" "$original"
}
trap cleanup EXIT
cp -p "$config" "$original"
{
    printf '%s\n' "$begin" 'PasswordAuthentication yes' 'PermitRootLogin yes' 'KbdInteractiveAuthentication yes' "$end"
    awk -v begin="$begin" -v end="$end" '
      $0 == begin { if (inside) exit 1; inside = 1; next }
      $0 == end { if (!inside) exit 1; inside = 0; next }
      !inside { print }
      END { if (inside) exit 1 }
    ' "$original"
} >"$candidate"
if [ ! -d /run/sshd ]; then
    install -d -m 0755 /run/sshd
fi
"$sshd" -t -f "$candidate"
effective=$("$sshd" -T -f "$candidate" -C user=root,host=localhost,addr=127.0.0.1)
for setting in 'passwordauthentication yes' 'permitrootlogin yes'; do
    if ! printf '%s\n' "$effective" | grep -Fxq "$setting"; then
        printf 'sshd effective setting is not %s\n' "$setting" >&2
        exit 1
    fi
done
if ! printf '%s\n' "$effective" | grep -Eq '^authenticationmethods (.* )?(any|password)( |$)'; then
    echo 'sshd AuthenticationMethods does not permit password-only login' >&2
    exit 1
fi
if ! cmp -s "$candidate" "$config"; then
    changed=1
    cp "$candidate" "$config"
fi
"$sshd" -t
if systemctl is-enabled --quiet ssh.socket; then
    systemctl restart ssh.socket
else
    systemctl enable "$unit"
fi
systemctl restart "$unit"
systemctl is-active --quiet "$unit"`

func (s *LxcService) configureSSH(name, password string) error {
	if err := s.setRootPassword(name, password); err != nil {
		return err
	}
	if _, err := lxcStorageCommand(60*time.Second, "exec", name, "--", "sh", "-c", provisionSSHScript); err != nil {
		return fmt.Errorf("验证或启动 OpenSSH: %w", err)
	}
	return nil
}
