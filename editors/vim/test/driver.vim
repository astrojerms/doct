set encoding=utf-8 fileformats=unix,dos nomore
let g:doct_executable = $DOCT
let g:doct_author = 'Sam'

" Independent CLI for fixtures and readback. Only Vim needs a shell here.
function! Doct(args) abort
  let argv = [$DOCT] + a:args
  let output = system(has('nvim') ? argv : join(map(argv, 'shellescape(v:val)')))
  if v:shell_error
    throw 'doct ' . a:args[0] . ' failed: ' . output
  endif
  return output
endfunction

function! DoctJSON(args) abort
  return json_decode(Doct(a:args + ['--json']))
endfunction

try
  let &runtimepath = escape($DOCT_RUNTIME, ',') . ',' . &runtimepath
  runtime plugin/doct.vim
  execute 'source ' . fnameescape($DOCT_RUNTIME . '/test/' . $DOCT_SUITE . '.vim')
catch
  call add(v:errors, v:throwpoint . ': ' . v:exception)
endtry
if !empty(v:errors)
  call writefile(v:errors + split(execute('messages'), "\n"), $HOME . '/errors')
  cquit
endif
call writefile([], $HOME . '/passed')
qa!
