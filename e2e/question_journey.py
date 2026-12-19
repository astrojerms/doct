"""Lee's keyboard side of the browser journey. Only stage names leave the PTY driver."""

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from presentation import (ESC, enable_recovery, no_plaintext, queue_reply, restore,
                          retry, terminal)

binary, url = sys.argv[1:]
DOWN, UP = ESC + '[B', ESC + '[A'


def stage(name):
    print(name, flush=True)
    return json.loads(input())


def session(*, interrupt=False):
    return terminal(binary, url, 'Lee', columns=224, rows=60, quit_keys=None if interrupt else b'q')


def editor(see, name, *, first=False):
    if not first:
        see('n', ' · ' + name + ' · ')
    see('a', 'Private answer · ' + name)


def queue(see, keys, count):
    see(keys + '\r', f'{count} unsent')


private = json.loads(input())
with session() as peer:
    screen = peer('', 'connected', '0 unsent', 'sneaky') + peer('V', 'No unsent work')
    assert all(text not in screen for text in private), 'browser draft reached terminal'
    peer(ESC, 'focus')

review = stage('reading')
follow = review['followup']
explanation = review['explanation']
value = review['clarification']
fields = (follow, *explanation.splitlines(), value, review['name'], review['note'])
with session(interrupt=True) as see:
    see('', 'connected', '0 unsent')
    see(':Questions\r', 'Question 1/', 'storage', 'log')
    see('\r', 'focus')
    see('t', 'raw', 'id: storage')
    see('t', 'rendered')
    see('P', 'storage', 'log')
    editor(see, 'storage', first=True)
    queue(see, ' ', 1)  # SQLite rather than Jo's log.
    see('r', 'Threads focus')
    seen = see('m', 'Messages 1/2', review['id'], review['opener'], 'log', review['reason'])
    assert review['revision'] in seen, 'missing original answer revision'
    see('n', 'Messages 2/2', review['agent'], 'by ada')
    see(ESC, 'Cancelled')
    queue_reply(see, follow, 2)
    see('P', 'Question 1/', 'storage')
    editor(see, 'evidence')
    queue(see, DOWN + DOWN + ' ' + UP + ' ', 3)  # Select load before crash.
    editor(see, 'priorities')
    queue(see, '', 4)
    editor(see, 'cutover')
    queue(see, DOWN + ' ', 5)
    editor(see, 'retries')
    see('11\r', 'Invalid integer', '11')
    queue(see, '\x150', 6)
    editor(see, 'verified')
    queue(see, '', 7)  # Deliberate confirmation with no checks.
    editor(see, 'recovery')
    see(ESC + '[200~' + value + ESC + '[201~', value)
    queue(see, '', 8)
    editor(see, 'name')
    queue(see, review['name'], 9)
    see('V', 'Review preview · 1/9', 'sqlite', 'Reply to #' + review['id'], follow)
    see('N', 'Cover note:')
    see(review['note'] + '\r', '9 unsent + note')
    see('nnn', 'Review preview · 4/9')
    see('e', 'Private answer · priorities')
    see('--\t' + explanation, *explanation.splitlines())
    see('', *explanation.splitlines(), 'period ends', size=(24, 80))
    see('\x0c', 'Ctrl+L return')
    see('\x0c', 'Private answer · priorities', *explanation.splitlines())
    see('', *explanation.splitlines(), size=(60, 224))
    no_plaintext(*fields)
    code = enable_recovery(see, composing=True)

no_plaintext(*fields, code=code)
stage('interrupted')
with session(interrupt=True) as see:
    see('', 'connected', '0 unsent')
    restored = restore(see, code)
    assert all(line in restored for line in explanation.splitlines()), 'lost unfinished rank explanation'
    see('\r', 'Review preview · 4/9', '9 unsent + note', 'No (false)', '[]')
    see('g', 'Reply to #' + review['id'], follow, review['note'])
    no_plaintext(*fields, code=code)
    stage('private')
    see('s', 'Unconfirmed · s retry exactly')

# The relay has received a real receipt. Neither reopening nor unlocking the
# frozen operation may retry or treat a refreshed discussion as confirmation.
no_plaintext(*fields, code=code)
with session() as see:
    see('', 'connected', '0 unsent')
    restore(see, code, pending=True)
    delivery = stage('uncertain')
    retry(see, delivery)
    no_plaintext(*fields, code=code)
