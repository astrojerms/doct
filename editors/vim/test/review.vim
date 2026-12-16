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
  call writefile(['# Jobs', ''] + diagram, path, 'b')
  edit jobs.md
  let source = bufnr('%')
  DoctThreads
  execute "normal 2j\<CR>"
  call s:Displayed(chosen.id, 'moved', 'edge', edges[1].target.element, 'Direction?')
  call assert_equal(-1, stridx(join(getline(1, '$')), edges[0].target.element))
  DoctReturn
  call s:At(source, 6, 1)
endfunction

call s:Review()
call s:Relocation()
call s:Boundaries()
call s:Edges()
