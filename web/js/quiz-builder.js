import { api } from './api.js';

function createDefaultQuestion() {
  return {
    question_text: '',
    question_type: 'MULTIPLE_CHOICE',
    time_limit_sec: 20,
    points: 1000,
    options: [
      { option_text: '', is_correct: true },
      { option_text: '', is_correct: false },
      { option_text: '', is_correct: false },
      { option_text: '', is_correct: false },
    ],
  };
}

export function initQuizBuilder({ onSaved, onCancel }) {
  const titleInput = document.getElementById('qb-title');
  const descInput = document.getElementById('qb-description');
  const questionsContainer = document.getElementById('qb-questions');
  const addQuestionBtn = document.getElementById('qb-add-question');
  const saveBtn = document.getElementById('qb-save');
  const cancelBtn = document.getElementById('qb-cancel');
  const errorBox = document.getElementById('qb-error');

  let questions = [createDefaultQuestion()];

  function showError(msg) {
    if (!msg) {
      errorBox.classList.add('hidden');
      errorBox.textContent = '';
      return;
    }
    errorBox.textContent = msg;
    errorBox.classList.remove('hidden');
  }

  function reset() {
    titleInput.value = '';
    descInput.value = '';
    questions = [createDefaultQuestion()];
    showError('');
    renderQuestions();
  }

  function renderQuestions() {
    questionsContainer.innerHTML = '';

    questions.forEach((q, qIdx) => {
      const card = document.createElement('div');
      card.className = 'bg-slate-900/80 border border-slate-700/80 rounded-2xl p-5 space-y-4 shadow-lg';

      // Header row
      const header = document.createElement('div');
      header.className = 'flex flex-wrap items-center justify-between gap-3';

      const badge = document.createElement('span');
      badge.className = 'inline-flex items-center px-3 py-1 rounded-full text-xs font-semibold bg-indigo-500/20 text-indigo-300 border border-indigo-500/30';
      badge.textContent = `Question ${qIdx + 1}`;
      header.appendChild(badge);

      const controls = document.createElement('div');
      controls.className = 'flex flex-wrap items-center gap-3';

      // Type select
      const typeSelect = document.createElement('select');
      typeSelect.className = 'bg-slate-800 border border-slate-600 rounded-lg px-2.5 py-1.5 text-xs text-slate-200 focus:outline-none focus:border-indigo-400';
      typeSelect.innerHTML = `
        <option value="MULTIPLE_CHOICE">Graded Quiz</option>
        <option value="POLL">Ungraded Poll</option>
      `;
      typeSelect.value = q.question_type;
      typeSelect.addEventListener('change', (e) => {
        q.question_type = e.target.value;
        if (q.question_type === 'POLL') {
          q.options.forEach((o) => {
            o.is_correct = false;
          });
          renderQuestions();
        }
      });
      controls.appendChild(typeSelect);

      // Time limit input
      const timeWrap = document.createElement('label');
      timeWrap.className = 'flex items-center gap-1.5 text-xs text-slate-300';
      timeWrap.innerHTML = '<span>Time (s)</span>';
      const timeInput = document.createElement('input');
      timeInput.type = 'number';
      timeInput.min = '5';
      timeInput.max = '300';
      timeInput.value = q.time_limit_sec;
      timeInput.className = 'w-16 bg-slate-800 border border-slate-600 rounded-lg px-2 py-1 text-xs text-white text-center focus:outline-none focus:border-indigo-400';
      timeInput.addEventListener('input', (e) => {
        q.time_limit_sec = parseInt(e.target.value, 10) || 20;
      });
      timeWrap.appendChild(timeInput);
      controls.appendChild(timeWrap);

      // Points input
      const ptsWrap = document.createElement('label');
      ptsWrap.className = 'flex items-center gap-1.5 text-xs text-slate-300';
      ptsWrap.innerHTML = '<span>Points</span>';
      const ptsInput = document.createElement('input');
      ptsInput.type = 'number';
      ptsInput.min = '0';
      ptsInput.max = '5000';
      ptsInput.step = '100';
      ptsInput.value = q.points;
      ptsInput.className = 'w-20 bg-slate-800 border border-slate-600 rounded-lg px-2 py-1 text-xs text-white text-center focus:outline-none focus:border-indigo-400';
      ptsInput.addEventListener('input', (e) => {
        q.points = parseInt(e.target.value, 10) || 1000;
      });
      ptsWrap.appendChild(ptsInput);
      controls.appendChild(ptsWrap);

      // Remove question button
      if (questions.length > 1) {
        const removeQBtn = document.createElement('button');
        removeQBtn.type = 'button';
        removeQBtn.className = 'text-xs font-medium text-rose-400 hover:text-rose-300 px-2 py-1 rounded-lg hover:bg-rose-500/10 transition';
        removeQBtn.textContent = 'Remove';
        removeQBtn.addEventListener('click', () => {
          questions.splice(qIdx, 1);
          renderQuestions();
        });
        controls.appendChild(removeQBtn);
      }

      header.appendChild(controls);
      card.appendChild(header);

      // Question text
      const qInput = document.createElement('input');
      qInput.type = 'text';
      qInput.placeholder = 'Enter your question or poll prompt...';
      qInput.value = q.question_text;
      qInput.className = 'w-full bg-slate-800/90 border border-slate-600 rounded-xl px-4 py-3 text-base text-white placeholder-slate-400 focus:outline-none focus:border-indigo-400';
      qInput.addEventListener('input', (e) => {
        q.question_text = e.target.value;
      });
      card.appendChild(qInput);

      // Options grid
      const optsWrap = document.createElement('div');
      optsWrap.className = 'grid grid-cols-1 md:grid-cols-2 gap-3';

      q.options.forEach((opt, oIdx) => {
        const row = document.createElement('div');
        row.className = `flex items-center gap-2.5 p-2.5 rounded-xl border ${
          opt.is_correct ? 'border-emerald-500/60 bg-emerald-500/10' : 'border-slate-700 bg-slate-800/50'
        }`;

        const letter = document.createElement('span');
        letter.className = 'w-7 h-7 flex items-center justify-center rounded-lg bg-slate-700 text-xs font-bold text-slate-200 shrink-0';
        letter.textContent = String.fromCharCode(65 + oIdx);
        row.appendChild(letter);

        const optInput = document.createElement('input');
        optInput.type = 'text';
        optInput.placeholder = `Option ${String.fromCharCode(65 + oIdx)}`;
        optInput.value = opt.option_text;
        optInput.className = 'flex-1 min-w-0 bg-transparent text-sm text-white placeholder-slate-400 focus:outline-none';
        optInput.addEventListener('input', (e) => {
          opt.option_text = e.target.value;
        });
        row.appendChild(optInput);

        const correctLabel = document.createElement('label');
        correctLabel.className = 'flex items-center gap-1.5 text-xs text-slate-300 cursor-pointer shrink-0 select-none';
        const correctCb = document.createElement('input');
        correctCb.type = 'checkbox';
        correctCb.checked = opt.is_correct;
        correctCb.disabled = q.question_type === 'POLL';
        correctCb.className = 'w-4 h-4 accent-emerald-500 rounded cursor-pointer';
        correctCb.addEventListener('change', (e) => {
          opt.is_correct = e.target.checked;
          renderQuestions();
        });
        correctLabel.appendChild(correctCb);
        const correctText = document.createElement('span');
        correctText.textContent = 'Correct';
        correctLabel.appendChild(correctText);
        row.appendChild(correctLabel);

        if (q.options.length > 2) {
          const delOpt = document.createElement('button');
          delOpt.type = 'button';
          delOpt.title = 'Remove option';
          delOpt.className = 'text-slate-400 hover:text-rose-400 px-1.5 text-sm font-bold';
          delOpt.textContent = '×';
          delOpt.addEventListener('click', () => {
            q.options.splice(oIdx, 1);
            renderQuestions();
          });
          row.appendChild(delOpt);
        }

        optsWrap.appendChild(row);
      });

      card.appendChild(optsWrap);

      if (q.options.length < 6) {
        const addOptBtn = document.createElement('button');
        addOptBtn.type = 'button';
        addOptBtn.className = 'text-xs font-medium text-indigo-300 hover:text-indigo-200 px-3 py-1.5 rounded-lg bg-indigo-500/10 hover:bg-indigo-500/20 border border-indigo-500/30 transition';
        addOptBtn.textContent = '+ Add Option';
        addOptBtn.addEventListener('click', () => {
          q.options.push({ option_text: '', is_correct: false });
          renderQuestions();
        });
        card.appendChild(addOptBtn);
      }

      questionsContainer.appendChild(card);
    });
  }

  addQuestionBtn.addEventListener('click', () => {
    questions.push(createDefaultQuestion());
    renderQuestions();
  });

  cancelBtn.addEventListener('click', () => {
    if (typeof onCancel === 'function') onCancel();
  });

  saveBtn.addEventListener('click', async () => {
    showError('');
    const title = titleInput.value.trim();
    const description = descInput.value.trim();

    if (!title) {
      showError('Quiz title is required.');
      return;
    }

    const cleanedQuestions = [];
    for (let i = 0; i < questions.length; i++) {
      const q = questions[i];
      const qText = q.question_text.trim();
      if (!qText) {
        showError(`Question ${i + 1} text cannot be empty.`);
        return;
      }

      const cleanedOpts = [];
      for (let j = 0; j < q.options.length; j++) {
        const oText = q.options[j].option_text.trim();
        if (!oText) {
          showError(`Question ${i + 1}, Option ${String.fromCharCode(65 + j)} cannot be empty.`);
          return;
        }
        cleanedOpts.push({
          option_text: oText,
          is_correct: q.question_type === 'POLL' ? false : Boolean(q.options[j].is_correct),
        });
      }

      if (cleanedOpts.length < 2) {
        showError(`Question ${i + 1} needs at least 2 options.`);
        return;
      }

      cleanedQuestions.push({
        question_text: qText,
        question_type: q.question_type,
        time_limit_sec: Math.max(5, Number(q.time_limit_sec) || 20),
        points: q.question_type === 'POLL' ? 0 : Math.max(100, Number(q.points) || 1000),
        options: cleanedOpts,
      });
    }

    saveBtn.disabled = true;
    saveBtn.textContent = 'Saving...';
    try {
      const created = await api.createQuiz({
        title,
        description,
        questions: cleanedQuestions,
      });
      reset();
      if (typeof onSaved === 'function') onSaved(created);
    } catch (err) {
      showError(err.message || 'Failed to save quiz.');
    } finally {
      saveBtn.disabled = false;
      saveBtn.textContent = 'Save Quiz';
    }
  });

  renderQuestions();
  return { reset };
}
