<?php

namespace App\Http\Requests\Finance;

use App\Enums\BudgetStatus;
use App\Http\Requests\Finance\Concerns\ResolvesFinanceRequestData;
use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class UpdateBudgetRequest extends FormRequest
{
    use ResolvesFinanceRequestData;

    public function authorize(): bool
    {
        return $this->authorizeFinanceManagement();
    }

    /**
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'name' => ['sometimes', 'required', 'string', 'max:255'],
            'status' => ['sometimes', 'required', Rule::enum(BudgetStatus::class)],
            'period_start_on' => ['nullable', 'date_format:Y-m-d'],
            'period_end_on' => ['nullable', 'date_format:Y-m-d'],
            'notes' => ['nullable', 'string', 'max:4000'],
        ];
    }
}
