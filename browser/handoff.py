"""Join the browser's live review through the real Linux terminal client."""

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'e2e'))
from presentation import finish, queue, send, terminal


binary, url, author = sys.argv[1:]
request = json.load(sys.stdin)
with terminal(binary, url, author, columns=230, rows=40) as see:
    if 'private' in request:
        screen = see('', 'connected', 'No threads yet', '0 unsent')
        screen += see('V', 'Review preview')
        screen += see('\x1b', 'No threads yet')
        for text in request['private']:
            assert text not in screen, f'Browser draft visible in terminal: {text}'
    else:
        first, second = request['threads']

        def discussion(thread):
            question, reply = thread['messages']
            return '#' + thread['id'], question['body'], reply['author'] + ': ' + reply['body']

        see('', 'connected', *discussion(first), 'p Proposals: 1')
        proposal, = first['suggestions']
        anchor = proposal['anchor']
        start = anchor['start']
        end = start + len(anchor['quote'].encode())
        see('p', 'Proposal 1/1', 'pending', first['id'], proposal['id'], anchor['revision'],
            f'bytes [{start},{end})', '- ' + json.dumps(anchor['quote']),
            '+ ' + json.dumps(proposal['replacement']), 'local editor')
        see('\x1b', 'Cancelled')
        see(']', *discussion(second))
        see('G0v$', 'Selection')
        queue(see, request['followup'])
        send(see)
        finish(see)
