function! s:Displayed(...) abort
  let view = join(getline(1, '$'), "\n")
  for text in a:000
    call assert_match('\V' . escape(text, '\'), view)
  endfor
endfunction

function! s:At(source, row, byte) abort
  call assert_equal(a:source, bufnr('%'))
  call assert_equal([a:row, a:byte], [line('.'), col('.')])
  call assert_false(&modified)
endfunction

function! s:Review() abort
  let path = 'plan.md'
  let prefix = "Café 界\tworker and "
  let lines = ["# Plan\r", "\r", prefix . "worker.\r", '']
  call writefile(lines, path, 'b')
  let start = strlen("# Plan\r\n\r\n" . prefix)
  let args = ['comment', path, '--author', 'Jo', '--quote', 'worker', '--start', string(start), '--body']
  call Doct(args + ['Who schedules it?'])
  let id = DoctJSON(args + ['Who owns it?']).thread.id
  call Doct(['suggest', path, id, '--with', 'reader', '--author', 'Jo'])
  let closed = DoctJSON(args + ['Archive this']).thread.id
  let resolved = DoctJSON(['resolve', path, closed]).thread
  call Doct(['unhighlight', path, closed, '--guard', resolved.controls[0].guard])
  let before = DoctJSON(['threads', path])
  let sidecar = readfile(path . '.doct.json', 'b')

  edit plan.md
  let source = bufnr('%')
  DoctThreads
  execute "normal j\<CR>"
  call s:Displayed(path, before.document_id, before.revision, id, 'open', 'attached', 'worker', 'Jo', 'Who owns it?')
  call assert_notmatch('Who schedules', join(getline(1, '$')))
  normal r
  stopinsert
  call setline(1, 'Discard this draft')
  DoctCancel
  call s:Displayed('Who owns it?')
  call assert_equal(sidecar, readfile(path . '.doct.json', 'b'))
  DoctReply
  stopinsert
  call assert_equal([''], getline(1, '$'))
  let draft = ['Assigned to **Renée**.', '', 'One per worker.']
  call setline(1, draft)
  DoctSend
  call s:Displayed(id, 'Sam', draft[0], draft[-1])
  DoctReturn
  call s:At(source, 3, strlen(prefix) + 1)

  let after = DoctJSON(['threads', path]).threads
  call assert_equal([before.threads[0], before.threads[2]], [after[0], after[2]])
  let answered = DoctJSON(['thread', path, id]).thread
  call assert_equal(after[1].messages, answered.messages)
  call assert_equal(2, len(answered.messages))
  call assert_equal(before.threads[1].messages[0], answered.messages[0])
  call assert_equal('Sam', answered.messages[1].author)
  call assert_equal(join(draft, "\n"), answered.messages[1].body)
  call assert_equal(before.threads[1].location, answered.location)
  call assert_equal(before.threads[1].suggestions, answered.suggestions)

  let sidecar = readfile(path . '.doct.json', 'b')
  execute 'DoctThread ' . closed
  call s:Displayed(closed, 'resolved', 'unhighlighted', 'Archive this')
  normal q
  call s:At(source, 3, strlen(prefix) + 1)
  call assert_equal(lines, readfile(path, 'b'))
  call assert_equal(sidecar, readfile(path . '.doct.json', 'b'))
endfunction

function! s:Relocation() abort
  let path = 'move.md'
  let passage = 'Use a unique queue for writes.'
  call writefile([passage, '', '# Storage'], path)
  let id = DoctJSON(['comment', path, '--quote', 'queue', '--body', 'What capacity?']).thread.id
  let sidecar = readfile(path . '.doct.json', 'b')
  edit move.md
  1move $
  write
  normal! gg0
  let source = bufnr('%')
  execute 'DoctThread ' . id
  call s:Displayed('moved', 'attached', 'What capacity?')
  execute "normal \<CR>"
  call s:At(source, 3, 14)
  call assert_equal(sidecar, readfile(path . '.doct.json', 'b'))

  for [state, contents] in [['ambiguous', ['# Storage', passage, passage]], ['detached', ['# Storage']]]
    call writefile(contents, path)
    edit!
    normal! gg0
    execute 'DoctThread ' . id
    call s:Displayed(state, 'queue', 'What capacity?')
    if state ==# 'detached'
      DoctReply
      stopinsert
      call setline(1, 'No queue needed.')
      DoctSend
      call s:Displayed(state, 'No queue needed.')
      let thread = DoctJSON(['thread', path, id]).thread
      call assert_equal(state, thread.location.state)
      call assert_equal('No queue needed.', thread.messages[1].body)
    endif
    let detail = bufnr('%')
    DoctReturn
    call assert_equal(detail, bufnr('%'), state)
    normal q
    call s:At(source, 1, 1)
  endfor
endfunction

function! s:Boundaries() abort
  " Neither the second half of CRLF nor a combining accent is a cursor position.
  call writefile(["Title\r", "Cafe\u0301.\r", ''], 'bytes.md', 'b')
  edit bytes.md
  let source = bufnr('%')
  for quote in ["\nCaf", "\u0301."]
    let id = DoctJSON(['highlight', 'bytes.md', '--quote', quote]).thread.id
    call cursor(1, 3)
    call s:At(source, 1, 3)
    execute 'DoctThread ' . id
    call s:Displayed(id)
    call assert_match('cannot represent', execute('DoctReturn'))
    normal q
    call s:At(source, 1, 3)
  endfor
endfunction

function! s:Evidence() abort
  let path = 'evidence.md'
  call writefile(['Café / Café'], path)
  let view = DoctJSON(['comment', path, '--quote', 'Café', '--start', '0',
        \ '--author', 'Ben', '--body', 'Check these figures.'])
  let id = view.thread.id
  let reply = ['reply', path, id, '--author', 'Ben', '--body']
  let human = DoctJSON(reply + ['Superseded wording']).thread
  let edited = DoctJSON(['edit', path, human.messages[-1].id, '--guard', human.controls[-1].guard,
        \ '--body', 'Revised figures.']).thread.messages[-1]
  let ask = ['request', path, id, '--to', 'Ben', '--author', 'Jo', '--body']
  let first = DoctJSON(ask + ['Check totals?']).thread.messages[-1].id
  let second = DoctJSON(ask + ['Approve?']).thread.messages[-1].id
  call Doct(ask + ['Check units?'])
  let prose = DoctJSON(reply + ['approved']).thread.messages[-1]
  let answer = ['--author', 'Ben', '--revision', view.revision, '--body']
  call Doct(['complete', path, first] + answer + ['Totals match.'])
  call Doct(['approve', path, second] + answer + ['approved'])

  " Local CLI authors have no agent flag. Model a shared review with an agent opener.
  let file = path . '.doct.json'
  let review = json_decode(join(readfile(file), "\n"))
  let review.threads[0].messages[0].agent = v:true
  call writefile([json_encode(review)], file)
  edit evidence.md
  DoctThreads
  call s:Displayed('agent "Ben"')
  execute "normal \<CR>"
  call s:Displayed('by agent "Ben" at ' . view.thread.created_at . "\n  Check these figures.",
        \ 'by "Ben" at ' . edited.created_at . "\n" . 'Edited by "' . edited.edited_by
        \ . '" at ' . edited.edited_at . "\n  Revised figures.",
        \ 'Message "' . prose.id . '" by "Ben" at ' . prose.created_at . "\n  approved")
  call assert_notmatch('Superseded wording', join(getline(1, '$')))
  call s:Displayed('Message "' . first . '"', 'Message "' . second . '"', 'Request to "Ben" (outstanding)',
        \ "Reviewed bytes [0, 5): Café\n  Approve?",
        \ 'Outcome: complete for request "' . first . '" (current)' . "\n  Totals match.",
        \ 'Outcome: approve for request "' . second . '" (current)' . "\n  approved")
  normal q

  " Neither another copy on the same revision nor the same copy on a new revision inherits approval.
  call Doct(['reattach', path, id, '--quote', 'Café', '--start', '8'])
  execute 'DoctThread ' . id
  call s:Displayed('attached at bytes [8, 13)', 'Reviewed bytes [0, 5): Café',
        \ 'Outcome: approve for request "' . second . '" (stale)')
  normal q
  call writefile(['Café / Café', '', 'New paragraph.'], path)
  edit!
  call Doct(['reattach', path, id, '--quote', 'Café', '--start', '0'])
  execute 'DoctThread ' . id
  call s:Displayed('attached at bytes [0, 5)', 'Reviewed revision: ' . view.revision,
        \ 'Request to "Ben" (stale)', 'Outcome: complete for request "' . first . '" (stale)',
        \ 'Outcome: approve for request "' . second . '" (stale)')
  normal q
endfunction

function! s:Answers() abort
  let path = 'answers.md'
  let view = DoctJSON(['threads', path])
  let [approval, checks, limit, details] = view.threads
  let id = approval.id
  let opener = approval.messages[0].id
  let question = DoctJSON(['questions', path]).questions[0]
  let reviewed = printf('Reviewed bytes [%d, %d)', question.start, question.end)
  call Doct(['edit', path, opener, '--guard', approval.controls[1].guard, '--body', 'Yes'])
  edit answers.md
  execute 'DoctThread ' . id
  call s:Displayed('Message "' . opener . '" by "Jo"', 'Edited by "local"',
        \ 'Design answer (current): approve = false (rejected)', "Explanation:\n  Yes",
        \ 'Question: "cutover"', question.digest, 'prompt: Ship?', reviewed,
        \ 'Reviewed revision: ' . view.revision)
  call assert_notmatch('Original explanation', join(getline(1, '$')))
  normal q

  for [thread, choice] in [[checks, 'checklist = []'], [limit, 'parameter = 0'], [details, 'clarify = "false"']]
    execute 'DoctThread ' . thread.id
    call s:Displayed('Design answer (current): ' . choice)
    normal q
  endfor

  " Even an unrelated save makes the unchanged fence stale.
  call append('$', 'New paragraph')
  write
  execute 'DoctThread ' . id
  call s:Displayed('Design answer (stale): approve = false (rejected)', reviewed,
        \ 'Reviewed revision: ' . view.revision)
  normal q
  undo
  write

  " Reattaching changes placement, never the choice or the original evidence.
  call Doct(['reattach', path, id, '--quote', 'Café'])
  DoctThreads
  execute "normal \<CR>"
  call s:Displayed('attached at bytes [0, 5)', 'Design answer (stale): approve = false (rejected)',
        \ 'prompt: Ship?', reviewed, "Explanation:\n  Yes")
  DoctReply
  stopinsert
  call setline(1, 'Answer to `cutover` (approve): `true`')
  DoctSend
  call s:Displayed('Design answer (stale): approve = false (rejected)', reviewed,
        \ 'by "Sam"', '  Answer to `cutover` (approve): `true`')
  normal q

  let posted = DoctJSON(['thread', path, id]).thread
  call assert_equal(approval.messages[0].answer, posted.messages[0].answer)
  call assert_false(has_key(posted.messages[1], 'answer'))
  call Doct(['delete', path, opener, '--guard', posted.controls[1].guard])
  execute 'DoctThread ' . id
  call s:Displayed('[withdrawn]', '  Answer to `cutover` (approve): `true`')
  call assert_notmatch('Design answer\|Reviewed bytes\|rejected\|Yes', join(getline(1, '$')))
  normal q

  call Doct(['delete-thread', path, details.id, '--guard', details.controls[0].guard])
  DoctThreads
  call assert_notmatch(details.id, join(getline(1, '$')))
  call assert_match('missing or hidden', execute('DoctThread ' . details.id))
  call assert_notmatch('clarify = "false"\|Original explanation', join(getline(1, '$')))
  normal q
endfunction

function! s:ImageVersions() abort
  let path = 'versions.md'
  call writefile(['<!-- id: panel -->', '![Queue](panel.svg)'], path)
  let versions = []
  for width in [40, 50]
    let svg = '<svg xmlns="http://www.w3.org/2000/svg" width="80" height="40">'
          \ . printf('<rect width="%d" height="20"/></svg>', width)
    call writefile([svg], 'panel.svg', 'b')
    let listing = DoctJSON(['artifacts', path, '--asset', 'panel.svg'])
    let image = listing.artifacts[0]
    let target = {'kind': 'region', 'artifact': image.target.artifact, 'image': image.image,
          \ 'rect': {'x': 1123, 'y': 100, 'width': 4000, 'height': 6000}}
    let thread = DoctJSON(['comment', path, '--asset', 'panel.svg', '--target', json_encode(target),
          \ '--revision', listing.revision, '--expected-document-id', listing.document_id, '--body', 'This box?']).thread
    call add(versions, [thread.id, sha256(svg)])
  endfor
  edit versions.md
  for i in [0, 1]
    execute 'DoctThread ' . versions[i][0]
    call s:Displayed('panel.svg x=1123 y=100 width=4000 height=6000', 'detached: unverified image',
          \ 'Original image SHA-256: ' . versions[i][1])
    call assert_notmatch(versions[1 - i][1], join(getline(1, '$')))
    normal q
  endfor
endfunction

function! s:Edges() abort
  let path = 'jobs.md'
  let chain = 'A --> B --> C'
  let diagram = ['```mermaid', 'flowchart LR', '%% id: jobs', chain, '```']
  call writefile(diagram, path)
  call Doct(['comment', path, '--quote', chain, '--body', 'Wording'])
  let view = DoctJSON(['artifacts', path])
  let edges = filter(view.artifacts[0].elements, 'v:val.kind ==# "edge"')
  for edge in edges
    call Doct(['comment', path, '--target', json_encode(edge.target), '--body', 'Direction?',
          \ '--expected-document-id', view.document_id, '--revision', view.revision])
  endfor
  let chosen = DoctJSON(['threads', path]).threads[2]
  let diagram[3] = 'A[Run] --> B --> C'
  call writefile(['# Jobs', ''] + diagram, path, 'b')
  edit jobs.md
  let source = bufnr('%')
  DoctThreads
  execute "normal 2j\<CR>"
  call s:Displayed(chosen.id, 'moved', 'edge', edges[1].target.element, 'Direction?')
  call s:Displayed('Reviewed revision: ' . view.revision, chain, 'Current preview: ' . diagram[3],
        \ 'Current revision: sha256:' . sha256(join(readfile(path, 'b'), "\n")))
  call assert_equal(-1, stridx(join(getline(1, '$')), edges[0].target.element))
  DoctReturn
  call s:At(source, 6, 1)
endfunction

call s:Review()
call s:Relocation()
call s:Boundaries()
call s:Evidence()
call s:Answers()
call s:ImageVersions()
call s:Edges()
