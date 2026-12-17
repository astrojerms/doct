"""Join the browser's live review through the real Linux terminal client."""

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / 'e2e'))
from presentation import finish, queue, send, terminal


def conversation():
    from presentation import enable_recovery, queue_reply, restore, retry

    # Keep the recovery code in this process only, across the two real PTYs.
    # Each acknowledgement lets the browser inspect the same presentation.
    def checkpoint(stage):
        print(stage, flush=True)
        return json.loads(input())

    with terminal(binary, url, author, columns=230, rows=40, quit_keys=None) as see:
        see('', 'connected', 'Host waiting', 'No threads yet')
        checkpoint('waiting')
        see('', 'Host reviewing', request['question'])
        checkpoint('reviewing')
        see('', 'Host responding')
        answer_id = checkpoint('responding')
        see('', '1 new reply')
        see('J', 'Reply 2/2')
        see('m', 'Messages 2/2', answer_id, 'Aster coordinates writes')
        see('\x1b', 'Cancelled')
        code = enable_recovery(see)
        queue_reply(see, request['followup'])
        see('\t', 'Document focus')
        see('G0v$', 'Selection')
        queue(see, request['other'], 2)
        see('V', 'Review preview', 'Reply to #', request['followup'], request['other'])
        see('N', 'Cover note:')
        see(request['note'] + '\r', '2 unsent + note', request['note'])
        checkpoint('private')
        see('s', 'Unconfirmed · s retry exactly')

    second = checkpoint('interrupted')
    with terminal(binary, url, author, columns=230, rows=40) as see:
        see('', 'connected', 'Host disconnected', 'Check my doct review', 'Juniper journal')
        restore(see, code, rebind=True, pending=True)
        retry(see, second)
        checkpoint('reconciled')
        see('', '1 new reply')
        see('J', 'Reply 2/2')
        see('m', 'Messages 2/2', second['comments'][0]['thread_id'], 'seventeen days')
        see('\x1b', 'Cancelled')
        checkpoint('answered')
        finish(see)


binary, url, author = sys.argv[1:]
request = json.loads(input())
if 'question' in request:
    conversation()
    sys.exit()
with terminal(binary, url, author, columns=230, rows=40) as see:
    if 'private' in request:
        screen = see('', 'connected', 'Manual', 'Check my doct review', 'No threads yet', '0 unsent')
        screen += see('V', 'Review preview')
        screen += see('\x1b', 'No threads yet')
        for text in request['private']:
            assert text not in screen, f'Browser draft visible in terminal: {text}'
    else:
        first, second = request['threads']

        def discussion(keys, thread, *markers):
            question, reply = thread['messages']
            see(keys, *markers, question['body'], reply['body'])
            see('m', 'Messages 1/2', thread['id'], question['id'],
                'by ' + question['author'] + ' · ', question['body'])
            see('n', 'Messages 2/2', reply['id'], 'by ' + reply['author'] + ' · ', reply['body'])
            # Returning from details repaints both bylines even when the authors
            # and timestamps are identical across the two discussions.
            see('\x1b', 'Cancelled', question['author'] + ' · ', reply['author'] + ' · ', 'UTC')

        discussion('', first, 'connected', 'p Proposals: 1')
        proposal, = first['suggestions']
        anchor = proposal['anchor']
        start = anchor['start']
        end = start + len(anchor['quote'].encode())
        see('p', 'Proposal 1/1', 'pending', first['id'], proposal['id'], anchor['revision'],
            f'bytes [{start},{end})', '- ' + json.dumps(anchor['quote']),
            '+ ' + json.dumps(proposal['replacement']), 'local editor')
        see('\x1b', 'Cancelled')
        discussion(']', second)
        see('G0v$', 'Selection')
        queue(see, request['followup'])
        send(see)
        finish(see)
